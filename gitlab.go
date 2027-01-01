package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

var gitlab = forge{id: appGitLab, name: "GitLab", cli: "glab", ref: reMerge, fetch: fetchMerges, texts: func() prTexts {
	return prTexts{
		noTool: tr("GitLab CLI not found"), noSignIn: tr("Not signed in to GitLab"),
		list: tr("Merge requests"), checks: tr("Pipeline of a merge request"),
		running: tr("Merge requests with a running pipeline"), failed: tr("Merge requests with a failed pipeline"),
		none: tr("No open merge requests"), notFound: tr("Merge request not found"), noChecks: tr("No pipeline"),
	}
}}

// Only fields that GitLab has had for years, because one unknown field makes an older server refuse everything.
// A signed-in user may ask for a complexity of 250; this is about 120.
const glQuery = `query($path:ID!,$iid:String!,$fixed:Boolean!){
currentUser{username authoredMergeRequests(state:opened,sort:UPDATED_DESC,first:20){count nodes{...f}}}
project(fullPath:$path)@include(if:$fixed){mergeRequest(iid:$iid){...f}}}
fragment f on MergeRequest{iid title state webUrl project{fullPath archived} approved approvedBy(first:1){nodes{id}}
headPipeline{id status project{fullPath} jobs(first:100,retried:false){count nodes{id name status allowFailure startedAt finishedAt}}}}`

// glMerge is a merge request as GitLab describes it.
type glMerge struct {
	IID, Title, State, WebURL string
	Project                   struct {
		FullPath string
		Archived bool
	}
	Approved     bool // also true if nobody has to approve it
	ApprovedBy   struct{ Nodes []struct{ ID string } }
	HeadPipeline *struct {
		ID, Status string
		Project    *struct{ FullPath string }
		Jobs       struct {
			Count int
			Nodes []glJob
		}
	}
}

type glJob struct {
	ID, Name, Status      string
	AllowFailure          bool
	StartedAt, FinishedAt time.Time
}

const glPath = `[A-Za-z0-9_][A-Za-z0-9_.-]*(?:/[A-Za-z0-9_][A-Za-z0-9_.-]*)+`

var (
	reMerge  = regexp.MustCompile(`^(` + glPath + `)!([1-9][0-9]{0,8})$`)
	reGLPath = regexp.MustCompile(`^` + glPath + `$`)
	reGLID   = regexp.MustCompile(`^gid://gitlab/Ci::([A-Za-z:]+)/([1-9][0-9]{0,18})$`)
	reGLHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)
	reGLSub  = regexp.MustCompile(`^(/[A-Za-z0-9_][A-Za-z0-9_.-]*)*$`)
)

// webBase returns the address of the server. That is https and the host, unless GitLab itself reports for this same
// host that it uses http or is in a folder. path is what follows the base in the address of the merge request.
func webBase(host, webURL, path string) string {
	u, err := url.Parse(webURL)
	if err == nil && (u.Scheme == "https" || u.Scheme == "http") && strings.EqualFold(u.Host, host) && u.User == nil {
		if sub, ok := strings.CutSuffix(u.Path, path); ok && reGLSub.MatchString(sub) {
			return u.Scheme + "://" + host + sub
		}
	}
	return "https://" + host
}

// newMerge returns false if GitLab sends something we cannot make a safe link of.
func newMerge(host string, g glMerge) (pull, bool) {
	project := g.Project.FullPath
	id := project + "!" + g.IID
	if !reMerge.MatchString(id) {
		return pull{}, false
	}
	path := "/" + project + "/-/merge_requests/" + g.IID
	base := webBase(host, g.WebURL, path)
	p := pull{id: id, repo: baseName(project), title: g.Title, url: base + path,
		merged: g.State == "merged", closed: g.State == "closed",
		approved: g.Approved && len(g.ApprovedBy.Nodes) > 0, state: checkWait}
	l := g.HeadPipeline
	if l == nil {
		return p, true
	}
	if l.Project != nil && reGLPath.MatchString(l.Project.FullPath) { // with a fork, the pipeline can be there
		project = l.Project.FullPath
	}
	pipeline := p.url + "/pipelines"
	if m := reGLID.FindStringSubmatch(l.ID); m != nil {
		pipeline = base + "/" + project + "/-/pipelines/" + m[2]
	}
	fail := false
	for _, n := range l.Jobs.Nodes {
		c := newJob(n)
		c.url = pipeline // also for a job that starts another pipeline, which has no page of its own
		if m := reGLID.FindStringSubmatch(n.ID); m != nil && m[1] == "Build" {
			c.url = base + "/" + project + "/-/jobs/" + m[2]
		}
		fail = fail || c.state == checkFail && c.why == whyNone
		if c.state != checkWork && c.state != checkWait {
			p.done++
		}
		p.checks = append(p.checks, c)
	}
	// GitLab knows best whether the pipeline still runs: jobs after one that waits for a person do not.
	switch l.Status {
	case "SUCCESS":
		p.state = checkOK
	case "FAILED":
		fail = true
	case "CANCELED":
		p.state, p.why = checkFail, whyCancelled
	case "SKIPPED":
		p.why = whySkipped
	case "MANUAL":
		p.why = whyManual
	case "SCHEDULED":
		p.why = whyScheduled
	default:
		p.state, p.running = checkWork, true
	}
	if fail {
		p.state, p.why = checkFail, whyNone
	}
	slices.SortStableFunc(p.checks, func(a, b check) int { return checkOrder[a.state] - checkOrder[b.state] })
	return p, true
}

func newJob(n glJob) check {
	c := check{name: n.Name, start: n.StartedAt, end: n.FinishedAt}
	switch n.Status {
	case "SUCCESS":
		c.state = checkOK
	case "FAILED":
		c.state = checkFail
		if n.AllowFailure {
			c.state, c.why = checkSkip, whyAllowed
		}
	case "CANCELED":
		c.state, c.why = checkFail, whyCancelled
		if n.AllowFailure {
			c.state = checkSkip
		}
	case "SKIPPED":
		c.state = checkSkip
	case "MANUAL":
		c.state, c.why = checkWait, whyManual
		if n.AllowFailure { // the pipeline does not wait for it
			c.state = checkSkip
		}
	case "SCHEDULED":
		c.state, c.why = checkWait, whyScheduled
	case "CREATED":
		c.state, c.why = checkWait, whyEarlier
	case "RUNNING", "CANCELING":
		c.state = checkWork
	default:
		c.state = checkWait
	}
	return c
}

// parseMerges also accepts an answer with errors in it, as long as the list is there.
func parseMerges(out []byte, host, chosen string) (prData, prState) {
	var a struct {
		Data *struct {
			CurrentUser *struct {
				AuthoredMergeRequests *struct {
					Count int
					Nodes []glMerge
				}
			}
			Project *struct{ MergeRequest *glMerge }
		}
		Errors []any
	}
	// GitLab gives an answer to everyone. Someone who is not signed in only has no user.
	if json.NewDecoder(bytes.NewReader(out)).Decode(&a) != nil || a.Data == nil || a.Data.CurrentUser == nil && len(a.Errors) > 0 {
		return prData{}, prFailed
	}
	if a.Data.CurrentUser == nil {
		return prData{}, prNoSignIn
	}
	list := a.Data.CurrentUser.AuthoredMergeRequests
	if list == nil {
		return prData{}, prFailed
	}
	d := prData{total: list.Count, asked: chosen}
	for _, n := range list.Nodes {
		if n.Project.Archived {
			d.total--
		} else if p, ok := newMerge(host, n); ok {
			d.open = append(d.open, p)
		}
	}
	if r := a.Data.Project; r != nil && r.MergeRequest != nil {
		if p, ok := newMerge(host, *r.MergeRequest); ok {
			d.fixed = &p
		}
	}
	return d, prOK
}

// glHost makes a host name of the setting of glab, which can also be an address.
func glHost(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s, _, _ = strings.Cut(s, "/")
	if s == "" {
		s = "gitlab.com"
	}
	return s, reGLHost.MatchString(s)
}

func fetchMerges(chosen string) (prData, prState) {
	glab := tools.find("glab")
	if glab == "" {
		return prData{}, prNoTool
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	env := append(os.Environ(), "GLAB_NO_PROMPT=1", "NO_PROMPT=1", "GLAB_CHECK_UPDATE=false", "GLAB_SEND_TELEMETRY=false")
	run := func(in []byte, args ...string) (string, string, error) {
		c := exec.CommandContext(ctx, glab, args...)
		c.WaitDelay = 2 * time.Second
		c.Dir = os.TempDir() // in the folder of a project, glab would use the server of that project
		c.Env = env
		c.Stdin = bytes.NewReader(in)
		hide(c)
		var stdout, stderr strings.Builder
		c.Stdout, c.Stderr = &stdout, &stderr
		err := c.Run()
		return stdout.String(), stderr.String(), err
	}
	// Many companies have a server of their own.
	name, _, err := run(nil, "config", "get", "host")
	if err != nil {
		return prData{}, prFailed
	}
	host, ok := glHost(name)
	if !ok {
		return prData{}, prFailed
	}
	vars := map[string]any{"path": "", "iid": "", "fixed": false}
	if m := reMerge.FindStringSubmatch(chosen); m != nil {
		vars = map[string]any{"path": m[1], "iid": m[2], "fixed": true}
	}
	body, err := json.Marshal(map[string]any{"query": glQuery, "variables": vars})
	if err != nil {
		return prData{host: host}, prFailed
	}
	args := []string{"api", "graphql", "--header", "Content-Type: application/json", "--input", "-"}
	if strings.Contains(host, ":") { // --hostname refuses a port
		env = append(env, "GITLAB_HOST="+host)
	} else {
		args = append(args, "--hostname", host)
	}
	out, stderr, err := run(body, args...)
	d, state := parseMerges([]byte(out), host, chosen)
	d.host = host
	if state == prFailed && err != nil && reNoAuth.MatchString(out+stderr) {
		state = prNoSignIn
	}
	return d, state
}

// reNoAuth matches what GitLab and glab say about a token that is wrong, revoked or expired.
var reNoAuth = regexp.MustCompile(`(?i)invalid token|invalid_token|invalid_grant|token (was|is) (revoked|expired)|\b401\b|unauthorized`)
