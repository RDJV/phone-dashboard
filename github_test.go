package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

var prNow = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func ghJob(name, status, conclusion string, id int, start, end string) string {
	at := func(s string) string {
		if s == "" {
			return "null"
		}
		return `"2026-12-29T` + s + `Z"`
	}
	return fmt.Sprintf(`{"__typename":"CheckRun","name":%q,"status":%q,"conclusion":%q,"startedAt":%s,"completedAt":%s,"databaseId":%d,"checkSuite":{"workflowRun":{"databaseId":7,"event":"pull_request","workflow":{"name":"CI"}}}}`,
		name, status, conclusion, at(start), at(end), id)
}

func ghPR(repo string, n int, state string, total int, rollup string, checks ...string) string {
	c := "null"
	if rollup != "" {
		c = fmt.Sprintf(`{"state":%q,"contexts":{"totalCount":%d,"nodes":[%s]}}`, rollup, total, strings.Join(checks, ","))
	}
	return fmt.Sprintf(`{"number":%d,"title":"Title %d","state":%q,"updatedAt":"2026-12-29T10:00:00Z","repository":{"nameWithOwner":%q},"commits":{"nodes":[{"commit":{"statusCheckRollup":%s}}]}}`, n, n, state, repo, c)
}

func ghAnswer(fixed string, open ...string) []byte {
	return []byte(fmt.Sprintf(`{"data":{"viewer":{"login":"me"},"search":{"issueCount":%d,"nodes":[%s]},"repository":{"pullRequest":%s}}}`, len(open), strings.Join(open, ","), fixed))
}

var (
	jobOK   = ghJob("test", "COMPLETED", "SUCCESS", 1, "11:00:00", "11:01:20")
	jobFail = ghJob("lint", "COMPLETED", "FAILURE", 2, "11:00:00", "12:00:05")
	jobStop = ghJob("mac", "COMPLETED", "CANCELLED", 3, "11:00:00", "11:15:00")
	jobRun  = ghJob("build", "IN_PROGRESS", "", 4, "11:57:30", "")
	jobWait = ghJob("deploy", "QUEUED", "", 5, "", "")
	jobSkip = ghJob("docs", "COMPLETED", "SKIPPED", 6, "11:00:00", "10:59:59")
)

func TestPullState(t *testing.T) {
	for name, x := range map[string]struct {
		pr      string
		state   string
		running bool
		sub, v  string
	}{
		"passed":                   {ghPR("me/app", 1, "OPEN", 2, "SUCCESS", jobOK, jobSkip), "ok", false, "app#1 · Passed", ""},
		"running":                  {ghPR("me/app", 1, "OPEN", 3, "PENDING", jobOK, jobRun, jobWait), "work", true, "app#1 · Running", "1/3"},
		"waits for a machine":      {ghPR("me/app", 1, "OPEN", 1, "PENDING", jobWait), "work", true, "app#1 · Running", "0/1"},
		"failed":                   {ghPR("me/app", 1, "OPEN", 2, "FAILURE", jobOK, jobFail), "fail", false, "app#1 · Failed: lint", ""},
		"cancelled counts too":     {ghPR("me/app", 1, "OPEN", 2, "FAILURE", jobFail, jobStop), "fail", false, "app#1 · Failed: lint +1", ""},
		"failed, but not finished": {ghPR("me/app", 1, "OPEN", 2, "FAILURE", jobRun, jobFail), "fail", true, "app#1 · Failed: lint", "1/2"},
		"no checks":                {ghPR("me/app", 1, "OPEN", 0, ""), "idle", false, "app#1 · No checks", ""},
		"merged":                   {ghPR("me/app", 1, "MERGED", 1, "SUCCESS", jobOK), "ok", false, "app#1 · Merged · Passed", ""},
		"failure past the limit":   {ghPR("me/app", 1, "OPEN", 150, "FAILURE", jobOK), "fail", false, "app#1 · Failed", ""},
		"another service": {ghPR("me/app", 1, "OPEN", 1, "FAILURE", `{"__typename":"StatusContext","context":"cov","state":"ERROR","createdAt":"2026-12-29T11:00:00Z"}`),
			"fail", false, "app#1 · Failed: cov", ""},
		"ran again": {ghPR("me/app", 1, "OPEN", 2, "SUCCESS", ghJob("test", "COMPLETED", "FAILURE", 8, "10:00:00", "10:01:00"), jobOK), "ok", false, "app#1 · Passed", ""},
		"ran again, other order": {ghPR("me/app", 1, "OPEN", 2, "SUCCESS", jobOK, ghJob("test", "COMPLETED", "FAILURE", 8, "10:00:00", "10:01:00")),
			"ok", false, "app#1 · Passed", ""},
		"runs again": {ghPR("me/app", 1, "OPEN", 2, "PENDING", jobOK, ghJob("test", "QUEUED", "", 8, "", "")), "work", true, "app#1 · Running", "0/1"},
	} {
		d, ok := parsePulls(ghAnswer("null", x.pr), "")
		if !ok || len(d.open) != 1 {
			t.Errorf("%s: not read", name)
			continue
		}
		p := d.open[0]
		if r := p.row(&github); p.state != x.state || p.running != x.running || r.Sub != x.sub || r.Value != x.v || r.Name != "Title 1" {
			t.Errorf("%s: %s %v %+v", name, p.state, p.running, r)
		}
	}
}

func TestPullApproved(t *testing.T) {
	for name, x := range map[string]struct {
		state, decision, reviews string
		want                     string
	}{
		"approved":                         {"OPEN", `"APPROVED"`, "APPROVED", "Approved"},
		"needs another one":                {"OPEN", `"REVIEW_REQUIRED"`, "APPROVED", ""},
		"changes requested":                {"OPEN", `"CHANGES_REQUESTED"`, "APPROVED CHANGES_REQUESTED", ""},
		"nobody looked":                    {"OPEN", "null", "", ""},
		"not required, approved":           {"OPEN", "null", "APPROVED", "Approved"},
		"not required, someone objects":    {"OPEN", "null", "APPROVED CHANGES_REQUESTED", ""},
		"not required, approval withdrawn": {"OPEN", "null", "DISMISSED", ""},
		"merged":                           {"MERGED", `"APPROVED"`, "APPROVED", ""},
	} {
		var reviews []string
		for _, s := range strings.Fields(x.reviews) {
			reviews = append(reviews, `{"state":"`+s+`"}`)
		}
		pr := strings.Replace(ghPR("me/app", 1, x.state, 1, "SUCCESS", jobOK), `{`,
			`{"reviewDecision":`+x.decision+`,"latestOpinionatedReviews":{"nodes":[`+strings.Join(reviews, ",")+`]},`, 1)
		d, ok := parsePulls(ghAnswer("null", pr), "")
		if !ok || len(d.open) != 1 {
			t.Errorf("%s: not read", name)
		} else if r := d.open[0].row(&github); r.Good != x.want {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestPullMetrics(t *testing.T) {
	ok, fail := ghPR("me/app", 1, "OPEN", 1, "SUCCESS", jobOK), ghPR("me/web", 2, "OPEN", 5, "FAILURE", jobOK, jobSkip, jobWait, jobRun, jobFail)
	d, _ := parsePulls(ghAnswer("null", ok, fail), "")
	ms := prMetrics(&github, d, true, prOK, "", prNow)
	names := func(id string) (got []string) {
		for _, r := range find(ms, id).Rows {
			got = append(got, r.Name+"|"+r.State+"|"+r.Value)
		}
		return
	}
	if got := names("github.prs"); !slices.Equal(got, []string{"Title 2|fail|3/5", "Title 1|ok|"}) { // trouble first
		t.Errorf("%q", got)
	}
	if got := names("github.checks"); !slices.Equal(got, []string{"Title 1|ok|", "test|ok|1:20"}) { // the one that changed last
		t.Errorf("%q", got)
	}
	if r, f := find(ms, "github.running"), find(ms, "github.failed"); *r.Value != 1 || *f.Value != 1 || find(ms, "github.prs").Text != "2 open" {
		t.Errorf("%+v %+v", r, f)
	}
	ms = prMetrics(&github, d, true, prOK, "me/web#2", prNow)
	if got := names("github.checks"); !slices.Equal(got, []string{"Title 2|fail|3/5", "lint|fail|1:00:05", "build|work|2 min", "deploy|idle|", "test|ok|1:20", "docs|done|"}) {
		t.Errorf("%q", got)
	}
	// A chosen pull request that is no longer open.
	d, _ = parsePulls(ghAnswer(ghPR("you/lib", 3, "MERGED", 1, "SUCCESS", jobOK), ok), "you/lib#3")
	if ms = prMetrics(&github, d, true, prOK, "you/lib#3", prNow); len(names("github.checks")) != 2 || len(names("github.prs")) != 1 {
		t.Errorf("%q", names("github.checks"))
	}
	for chosen, want := range map[string]string{"you/lib#4": "Fetching"} {
		if got := find(prMetrics(&github, d, true, prOK, chosen, prNow), "github.checks"); len(got.Rows) != 0 || got.Empty != want {
			t.Errorf("%s: %+v", chosen, got)
		}
	}
	// GitHub reports an error for it, but the rest of the answer counts.
	d, read := parsePulls([]byte(`{"data":{"viewer":{"login":"me"},"search":{"issueCount":0,"nodes":[]},"repository":{"pullRequest":null}},"errors":[{"type":"NOT_FOUND"}]}`), "you/lib#4")
	if got := find(prMetrics(&github, d, read, prOK, "you/lib#4", prNow), "github.checks"); got.Empty != "Pull request not found" {
		t.Errorf("%+v", got)
	}
	for state, want := range map[prState]string{prNoTool: "GitHub CLI not found", prNoSignIn: "Not signed in to GitHub", prFailed: "Could not fetch"} {
		ms := prMetrics(&github, prData{}, false, state, "", prNow)
		if find(ms, "github.prs").Empty != want || find(ms, "github.failed").Note != want || find(ms, "github.failed").Value != nil {
			t.Errorf("%s: %+v", want, ms)
		}
	}
	for _, bad := range []string{"", "x", `{"message":"Bad credentials"}`, `{"data":null}`} {
		if _, ok := parsePulls([]byte(bad), ""); ok {
			t.Errorf("%q is accepted", bad)
		}
	}
}

// The app only asks GitHub when a screen needs it, and more often while something is running.
func TestPullsAskWhenNeeded(t *testing.T) {
	wanted, chosen, answer, state := false, "", ghPR("me/app", 1, "OPEN", 1, "SUCCESS", jobOK), prOK
	asked := make(chan string, 1)
	f := github
	f.fetch = func(c string) (prData, prState) {
		asked <- c
		d, _ := parsePulls(ghAnswer("null", answer), c)
		return d, state
	}
	g := &prClient{forge: &f, wanted: func() bool { return wanted }, chosen: func() string { return chosen }}
	at := time.Now()
	step := func(name string, after time.Duration, want bool) {
		t.Helper()
		at = at.Add(after)
		g.metrics(at)
		g.mu.Lock()
		busy := g.busy
		g.mu.Unlock()
		got := busy
		select {
		case <-asked:
			got = true
		default:
			if busy {
				<-asked
			}
		}
		if got != want {
			t.Errorf("%s: asked is %v", name, got)
		}
		for { // the answer is in
			g.mu.Lock()
			busy := g.busy
			g.mu.Unlock()
			if !busy {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	step("not on a screen", 0, false)
	wanted = true
	step("the first time", 0, true)
	step("nothing is running", time.Minute, false)
	answer = ghPR("me/app", 1, "OPEN", 1, "PENDING", jobRun)
	step("after two minutes", time.Minute, true)
	step("something is running", 10*time.Second, false)
	step("half a minute later", 20*time.Second, true)
	chosen = "me/web#2"
	step("another choice", time.Second, true)
	step("the same choice", time.Second, false)
	state = prFailed
	step("no answer", 30*time.Second, true)
	if len(g.data.open) != 1 {
		t.Error("one failure should not empty the list")
	}
	g.at = at.Add(-prStale - time.Second)
	if g.metrics(at); len(g.data.open) != 0 {
		t.Error("old data stays on the screen")
	}
}

// The phone can only open what is in a list, and only at github.com.
func TestOpenPull(t *testing.T) {
	a, _, _ := localApp(t)
	h := newServer(a.displayRoutes()).Handler
	if c := ask(h, "POST", "localhost:8765", "/open/"+lineKey("x"), "1").Code; c != http.StatusNotFound {
		t.Errorf("without GitHub: %d", c)
	}
	other := `{"__typename":"CheckRun","name":"bot","status":"COMPLETED","conclusion":"SUCCESS","databaseId":9,"detailsUrl":"https://evil.example","checkSuite":{"workflowRun":null}}`
	d, _ := parsePulls(ghAnswer(ghPR("you/lib", 3, "MERGED", 1, "SUCCESS", jobOK), ghPR("me/app", 1, "OPEN", 2, "SUCCESS", jobOK, other), ghPR("me/a b&calc", 5, "OPEN", 0, "")), "you/lib#3")
	if len(d.open) != 1 {
		t.Errorf("a strange name is accepted: %+v", d.open)
	}
	a.sampler.pulls = []*prClient{{forge: &github, data: d}}
	var opened []string
	var fail error
	a.opener = &opener{url: func(u string) error { opened = append(opened, u); return fail }}
	const pr = "https://github.com/me/app/pull/1"
	for _, x := range []struct {
		id, header string
		code       int
		want       []string
	}{
		{lineKey(pr), "1", 204, []string{pr}},
		{lineKey("https://github.com/me/app/actions/runs/7/job/1"), "1", 204, []string{"https://github.com/me/app/actions/runs/7/job/1"}},
		{lineKey(pr + "/checks"), "1", 204, []string{pr + "/checks"}},
		{lineKey("https://github.com/you/lib/pull/3"), "1", 204, []string{"https://github.com/you/lib/pull/3"}},
		{lineKey(pr), "", 403, nil},
		{lineKey("https://github.com/me/other/pull/1"), "1", 404, nil},
		{"https:%2F%2Fevil.example", "1", 404, nil},
	} {
		opened, a.opener.next = nil, time.Time{}
		if c := ask(h, "POST", "localhost:8765", "/open/"+x.id, x.header).Code; c != x.code || !slices.Equal(opened, x.want) {
			t.Errorf("%s: %d %q", x.id, c, opened)
		}
	}
	fail, a.opener.next = errors.New("broken"), time.Time{}
	if c := ask(h, "POST", "localhost:8765", "/open/"+lineKey(pr), "1").Code; c != 500 {
		t.Errorf("an error should be visible: %d", c)
	}
}

func TestChoosePull(t *testing.T) {
	a, config, _ := localApp(t)
	a.sampler.pulls = []*prClient{newPRClient(&github, a.cfg), newPRClient(&gitlab, a.cfg)}
	h := newServer(a.settingsRoutes()).Handler
	put := func(forge, id string) int {
		body, _ := json.Marshal(map[string]string{"id": id})
		if id == "{" {
			body = []byte(id)
		}
		r := httptest.NewRequest("PUT", "http://localhost:8790/api/pull/"+forge, bytes.NewReader(body))
		r.Header.Set("X-Dashboard", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for forge, bad := range map[string][]string{
		"github": {"{", "x", "a/b", "a/b#0", "a/b/c#1", "a/b#1\n", "a/b?x#1", "a/b!1"},
		"gitlab": {"{", "x", "a/b", "a!1", "a/b!0", "a/../b!1", "a//b!1", "/a/b!1", "a/b!1\n", "a/b?x!1", "a/b#1"},
	} {
		for _, id := range bad {
			if c := put(forge, id); c != http.StatusBadRequest || a.cfg.pull(forge) != "" {
				t.Errorf("%s %q: %d", forge, id, c)
			}
		}
	}
	if c := put("other", "a/b#1"); c != http.StatusNotFound {
		t.Errorf("an unknown service: %d", c)
	}
	for _, x := range [][2]string{{"me/my.app_1#12", "team/sub.group/my-app!7"}, {"", "me/app!1"}, {"", ""}} { // one does not change the other
		for i, forge := range []string{"github", "gitlab"} {
			if c := put(forge, x[i]); c != http.StatusNoContent {
				t.Errorf("%q: %d", x[i], c)
			}
		}
		cfg, err := loadConfig(config)
		if err != nil || cfg.pull("github") != x[0] || cfg.pull("gitlab") != x[1] {
			t.Errorf("%q is not saved: %v", x, err)
		}
		var s struct{ Pulls map[string]prChoice }
		json.Unmarshal(ask(h, "GET", "localhost:8790", "/api/state", "").Body.Bytes(), &s)
		if s.Pulls["github"].Chosen != x[0] || s.Pulls["gitlab"].Chosen != x[1] {
			t.Errorf("the settings page does not see %q: %+v", x, s.Pulls)
		}
	}
}
