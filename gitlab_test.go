package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func glJobJSON(name, status string, allowed bool, id int, start, end string) string {
	at := func(s string) string {
		if s == "" {
			return "null"
		}
		return `"2026-12-29T` + s + `Z"`
	}
	return fmt.Sprintf(`{"id":"gid://gitlab/Ci::Build/%d","name":%q,"status":%q,"allowFailure":%v,"startedAt":%s,"finishedAt":%s}`, id, name, status, allowed, at(start), at(end))
}

func glMR(project string, n int, state, status string, jobs ...string) string {
	l := "null"
	if status != "" {
		l = fmt.Sprintf(`{"id":"gid://gitlab/Ci::Pipeline/70","status":%q,"project":{"fullPath":%q},"jobs":{"count":%d,"nodes":[%s]}}`, status, project, len(jobs), strings.Join(jobs, ","))
	}
	return fmt.Sprintf(`{"iid":"%d","title":"Title %d","state":%q,"webUrl":"https://gitlab.example.com/%s/-/merge_requests/%d","project":{"fullPath":%q,"archived":false},"headPipeline":%s}`, n, n, state, project, n, project, l)
}

func glAnswer(fixed string, open ...string) []byte {
	return []byte(fmt.Sprintf(`{"data":{"currentUser":{"username":"me","authoredMergeRequests":{"count":%d,"nodes":[%s]}},"project":{"mergeRequest":%s}}}`, len(open), strings.Join(open, ","), fixed))
}

const glTestHost = "gitlab.example.com"

var (
	glOK      = glJobJSON("test", "SUCCESS", false, 1, "11:00:00", "11:01:20")
	glFail    = glJobJSON("lint", "FAILED", false, 2, "11:00:00", "11:00:05")
	glAllowed = glJobJSON("audit", "FAILED", true, 3, "11:00:00", "11:00:05")
	glRun     = glJobJSON("build", "RUNNING", false, 4, "11:57:30", "")
	glPending = glJobJSON("mac", "PENDING", false, 5, "", "")
	glCreated = glJobJSON("package", "CREATED", false, 6, "", "")
	glManual  = glJobJSON("deploy", "MANUAL", false, 7, "", "")
	glExtra   = glJobJSON("preview", "MANUAL", true, 8, "", "")
	glStop    = glJobJSON("docs", "CANCELED", false, 9, "", "")
	glSkip    = glJobJSON("pages", "SKIPPED", false, 10, "", "")
	glLater   = glJobJSON("rollout", "SCHEDULED", false, 11, "", "")
)

func TestMergeState(t *testing.T) {
	for name, x := range map[string]struct {
		mr      string
		state   string
		running bool
		sub, v  string
	}{
		"passed":                       {glMR("me/app", 1, "opened", "SUCCESS", glOK, glExtra), "ok", false, "app!1 · Passed", ""},
		"a failure that is allowed":    {glMR("me/app", 1, "opened", "SUCCESS", glOK, glAllowed), "ok", false, "app!1 · Passed", ""},
		"running":                      {glMR("me/app", 1, "opened", "RUNNING", glOK, glRun, glPending, glCreated), "work", true, "app!1 · Running", "1/4"},
		"starts":                       {glMR("me/app", 1, "opened", "CREATED"), "work", true, "app!1 · Running", ""},
		"failed":                       {glMR("me/app", 1, "opened", "FAILED", glOK, glFail, glSkip), "fail", false, "app!1 · Failed: lint", ""},
		"failed, but not finished":     {glMR("me/app", 1, "opened", "RUNNING", glRun, glFail), "fail", true, "app!1 · Failed: lint", "1/2"},
		"failed without a job":         {glMR("me/app", 1, "opened", "FAILED"), "fail", false, "app!1 · Failed", ""},
		"cancelled":                    {glMR("me/app", 1, "opened", "CANCELED", glOK, glStop), "fail", false, "app!1 · Cancelled", ""},
		"cancelled after a failure":    {glMR("me/app", 1, "opened", "CANCELED", glFail, glStop), "fail", false, "app!1 · Failed: lint +1", ""},
		"waits for a person":           {glMR("me/app", 1, "opened", "MANUAL", glOK, glManual, glCreated), "idle", false, "app!1 · Waiting for someone to start it", ""},
		"starts later":                 {glMR("me/app", 1, "opened", "SCHEDULED", glOK, glLater), "idle", false, "app!1 · Scheduled", ""},
		"skipped":                      {glMR("me/app", 1, "opened", "SKIPPED", glSkip), "idle", false, "app!1 · Skipped", ""},
		"no pipeline":                  {glMR("me/app", 1, "opened", ""), "idle", false, "app!1 · No pipeline", ""},
		"merged, in a group in groups": {glMR("team/sub/deep/app", 1, "merged", "SUCCESS", glOK), "ok", false, "app!1 · Merged · Passed", ""},
		"closed":                       {glMR("me/app", 1, "closed", "SUCCESS", glOK), "ok", false, "app!1 · Closed · Passed", ""},
	} {
		d, state := parseMerges(glAnswer("null", x.mr), glTestHost, "")
		if state != prOK || len(d.open) != 1 {
			t.Errorf("%s: not read", name)
			continue
		}
		p := d.open[0]
		if r := p.row(&gitlab); p.state != x.state || p.running != x.running || r.Sub != x.sub || r.Value != x.v || r.Name != "Title 1" || r.App != "gitlab" {
			t.Errorf("%s: %s %v %+v", name, p.state, p.running, r)
		}
	}
}

func TestMergeApproved(t *testing.T) {
	const someone = `{"id":"gid://gitlab/User/1"}`
	for name, x := range map[string]struct {
		state    string
		approved bool
		by, want string
	}{
		"approved":            {"opened", true, someone, "Approved"},
		"nobody has to":       {"opened", true, "", ""},
		"needs another one":   {"opened", false, someone, ""},
		"merged, so it is in": {"merged", true, someone, ""},
	} {
		mr := strings.Replace(glMR("me/app", 1, x.state, "SUCCESS", glOK), `{`, fmt.Sprintf(`{"approved":%v,"approvedBy":{"nodes":[%s]},`, x.approved, x.by), 1)
		d, state := parseMerges(glAnswer("null", mr), glTestHost, "")
		if state != prOK || len(d.open) != 1 {
			t.Errorf("%s: not read", name)
		} else if r := d.open[0].row(&gitlab); r.Good != x.want {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestMergeMetrics(t *testing.T) {
	ok, busy := glMR("me/app", 1, "opened", "SUCCESS", glOK), glMR("team/web", 2, "opened", "RUNNING", glOK, glAllowed, glCreated, glPending, glManual, glRun, glFail, glExtra)
	archived := strings.Replace(glMR("me/old", 3, "opened", ""), `"archived":false`, `"archived":true`, 1)
	d, _ := parseMerges(glAnswer("null", ok, busy, archived), glTestHost, "")
	ms := prMetrics(&gitlab, d, true, prOK, "team/web!2", prNow)
	list := find(ms, "gitlab.prs")
	if list.Text != "2 open" || list.Group != "GitLab" || len(list.Rows) != 2 || list.Rows[0].Name != "Title 2" {
		t.Errorf("%+v", list)
	}
	if r, f := find(ms, "gitlab.running"), find(ms, "gitlab.failed"); *r.Value != 1 || *f.Value != 1 {
		t.Errorf("%+v %+v", r, f)
	}
	var got []string
	for _, r := range find(ms, "gitlab.checks").Rows {
		got = append(got, r.Name+"|"+r.State+"|"+r.Sub+"|"+r.Value)
	}
	if want := []string{"Title 2|fail|web!2 · Failed: lint|4/8", "lint|fail|Failed|0:05", "build|work|Running|2 min", "package|idle|Waiting for earlier jobs|", "mac|idle|Waiting for a machine|",
		"deploy|idle|Waiting for someone to start it|", "test|ok||1:20", "audit|done|Failed, but allowed|", "preview|done|Waiting for someone to start it|"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	d, _ = parseMerges(glAnswer(glMR("team/lib", 9, "merged", "SUCCESS", glOK), ok), glTestHost, "team/lib!9")
	if ms = prMetrics(&gitlab, d, true, prOK, "team/lib!9", prNow); len(find(ms, "gitlab.checks").Rows) != 2 || len(find(ms, "gitlab.prs").Rows) != 1 {
		t.Errorf("%+v", ms)
	}
	d, _ = parseMerges([]byte(`{"data":{"currentUser":{"authoredMergeRequests":{"count":0,"nodes":[]}},"project":null}}`), glTestHost, "team/lib!4")
	if ms = prMetrics(&gitlab, d, true, prOK, "team/lib!4", prNow); find(ms, "gitlab.checks").Empty != "Merge request not found" || find(ms, "gitlab.prs").Empty != "No open merge requests" {
		t.Errorf("%+v", ms)
	}
	for state, want := range map[prState]string{prNoTool: "GitLab CLI not found", prNoSignIn: "Not signed in to GitLab", prFailed: "Could not fetch"} {
		if ms := prMetrics(&gitlab, prData{}, false, state, "", prNow); find(ms, "gitlab.prs").Empty != want || find(ms, "gitlab.failed").Note != want {
			t.Errorf("%s: %+v", want, ms)
		}
	}
}

// What glab 1.141 really prints.
func TestMergeAnswers(t *testing.T) {
	for out, want := range map[string]prState{
		`{"data":{"currentUser":null}}`:                                  prNoSignIn,
		`{"errors":[{"message":"Invalid token"}]}glab: Invalid token`:    prFailed, // becomes prNoSignIn through the text
		`{"data":null,"errors":[{"message":"Field 'x' doesn't exist"}]}`: prFailed,
		`{"data":{"currentUser":null},"errors":[{"message":"Timeout"}]}`: prFailed,
		`{"data":{"currentUser":{"authoredMergeRequests":null}}}`:        prFailed,
		"":                         prFailed,
		"<html>Bad gateway</html>": prFailed,
	} {
		if _, got := parseMerges([]byte(out), glTestHost, ""); got != want {
			t.Errorf("%s: %d", out, got)
		}
	}
	for s, want := range map[string]bool{"glab: Invalid token": true, "GET https://x/api: 401 {message: 401 Unauthorized}": true, "dial tcp: lookup x: no such host": false, "job 14012": false} {
		if reNoAuth.MatchString(s) != want {
			t.Errorf("%q", s)
		}
	}
	for in, want := range map[string]string{"gitlab.com\n": "gitlab.com", "": "gitlab.com", "https://GitLab.example.com/": "gitlab.example.com", "git.example.com:8443": "git.example.com:8443",
		"example.com/gitlab": "example.com", "-x": "", "a b": "", "a@b": "", "--input": ""} {
		if got, ok := glHost(in); ok != (want != "") || ok && got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
}

// The addresses always go to the server of the user, whatever the answer says.
func TestMergeAddress(t *testing.T) {
	const path = "/me/app/-/merge_requests/1"
	for in, want := range map[string]string{
		"https://gitlab.example.com" + path:         "https://gitlab.example.com",
		"http://GitLab.example.com" + path:          "http://gitlab.example.com",
		"https://gitlab.example.com/git/lab" + path: "https://gitlab.example.com/git/lab",
		"https://evil.example" + path:               "https://gitlab.example.com",
		"https://gitlab.example.com@evil" + path:    "https://gitlab.example.com",
		"https://x@gitlab.example.com" + path:       "https://gitlab.example.com",
		"file://gitlab.example.com" + path:          "https://gitlab.example.com",
		"https://gitlab.example.com/a&b" + path:     "https://gitlab.example.com",
		"https://gitlab.example.com/.." + path:      "https://gitlab.example.com",
		"https://gitlab.example.com/other":          "https://gitlab.example.com",
		"":                                          "https://gitlab.example.com",
	} {
		if got := webBase(glTestHost, in, path); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// The phone can only open what is in a list, and only at the server of the user.
func TestOpenMerge(t *testing.T) {
	a, _, _ := localApp(t)
	h := newServer(a.displayRoutes()).Handler
	bridge := `{"id":"gid://gitlab/Ci::Bridge/5","name":"child","status":"SUCCESS"}`
	strange := `{"id":"gid://gitlab/Ci::Build/5/../../x","name":"odd","status":"SUCCESS"}`
	fork := strings.Replace(glMR("me/app", 1, "opened", "SUCCESS", glOK, bridge, strange), `"project":{"fullPath":"me/app"},"jobs"`, `"project":{"fullPath":"fork/app"},"jobs"`, 1)
	d, _ := parseMerges(glAnswer(glMR("team/sub/lib", 3, "merged", "SUCCESS", glSkip), fork, glMR("me/a b&calc", 5, "opened", "")), glTestHost, "team/sub/lib!3")
	if len(d.open) != 1 {
		t.Errorf("a strange name is accepted: %+v", d.open)
	}
	gh, _ := parsePulls(ghAnswer("null", ghPR("me/app", 1, "OPEN", 1, "SUCCESS", jobOK)), "")
	a.sampler.pulls = []*prClient{{forge: &github, data: gh}, {forge: &gitlab, data: d}}
	var opened []string
	a.opener = &opener{url: func(u string) error { opened = append(opened, u); return nil }}
	const base = "https://gitlab.example.com"
	for u, code := range map[string]int{
		base + "/me/app/-/merge_requests/1":       204,
		base + "/fork/app/-/jobs/1":               204,
		base + "/fork/app/-/pipelines/70":         204, // for the job that starts another pipeline
		base + "/team/sub/lib/-/merge_requests/3": 204,
		base + "/team/sub/lib/-/jobs/10":          204,
		"https://github.com/me/app/pull/1":        204,
		base + "/me/other/-/merge_requests/1":     404,
		base + "/me/app/-/jobs/1":                 404,
	} {
		opened, a.opener.next = nil, time.Time{}
		c := ask(h, "POST", "localhost:8765", "/open/"+lineKey(u), "1").Code
		if c != code || c == 204 && !slices.Equal(opened, []string{u}) || c != 204 && opened != nil {
			t.Errorf("%s: %d %q", u, c, opened)
		}
	}
	if c := ask(h, "POST", "localhost:8765", "/open/"+lineKey(base+"/me/app/-/merge_requests/1"), "").Code; c != http.StatusForbidden {
		t.Errorf("without the header: %d", c)
	}
}
