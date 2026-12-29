package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The open pull requests of the user and their checks, such as GitHub Actions. We ask for them with GitHub's own
// command, gh. That handles signing in itself; we do not read any credentials. One request costs 1 of the 5000
// points that GitHub gives per hour.
const (
	prBusy  = 30 * time.Second // how often to ask while a check is running
	prCalm  = 2 * time.Minute
	prStale = 15 * time.Minute // without an answer, what we know is no longer shown after this
)

const checkFields = `number title state updatedAt repository{nameWithOwner} commits(last:1){nodes{commit{statusCheckRollup{state contexts(first:100){totalCount nodes{
__typename
... on CheckRun{name status conclusion startedAt completedAt databaseId checkSuite{workflowRun{databaseId event workflow{name}}}}
... on StatusContext{context state createdAt}}}}}}}`

const prQuery = `query($owner:String!,$repo:String!,$number:Int!,$fixed:Boolean!){
viewer{login}
search(query:"is:pr is:open archived:false author:@me sort:updated-desc",type:ISSUE,first:20){issueCount nodes{...on PullRequest{...f}}}
repository(owner:$owner,name:$repo)@include(if:$fixed){pullRequest(number:$number){...f}}}
fragment f on PullRequest{` + checkFields + `}`

// ghPull is a pull request as GitHub describes it.
type ghPull struct {
	Number     int
	Title      string
	State      string
	UpdatedAt  time.Time
	Repository struct{ NameWithOwner string }
	Commits    struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *struct {
					State    string
					Contexts struct {
						TotalCount int
						Nodes      []ghCheck
					}
				}
			}
		}
	}
}

type ghCheck struct {
	Typename                 string `json:"__typename"`
	Name, Status, Conclusion string // a job
	StartedAt, CompletedAt   time.Time
	DatabaseID               int64
	Context, State           string // a status that another service reports
	CreatedAt                time.Time
	CheckSuite               struct{ WorkflowRun *ghRun }
}

type ghRun struct {
	DatabaseID int64
	Event      string
	Workflow   struct{ Name string }
}

// The states of a check and of a pull request are also those of its line on the screen.
const (
	checkFail = "fail"
	checkWork = "work"
	checkWait = "idle" // waits for a machine
	checkOK   = "ok"
	checkSkip = "done"
)

var checkOrder = map[string]int{checkFail: 0, checkWork: 1, checkWait: 2, checkOK: 3, checkSkip: 4}

type check struct {
	name, workflow, event string
	state                 string
	cancelled             bool
	start, end            time.Time
	url                   string
}

type pull struct {
	id, repo, title, url string // id is owner/repo#12, repo only the last part
	merged, closed       bool
	checks               []check
	state                string // fail, work, ok, or idle without checks
	running              bool   // also when something has already failed
	done                 int
}

var rePull = regexp.MustCompile(`^([A-Za-z0-9-]+)/([A-Za-z0-9._-]+)#([1-9][0-9]{0,8})$`)

// newPull returns false if GitHub sends something we cannot make a safe link of.
func newPull(g ghPull) (pull, bool) {
	id := g.Repository.NameWithOwner + "#" + itoa(g.Number)
	if !rePull.MatchString(id) {
		return pull{}, false
	}
	base := "https://github.com/" + g.Repository.NameWithOwner
	p := pull{id: id, repo: baseName(g.Repository.NameWithOwner), title: g.Title, url: base + "/pull/" + itoa(g.Number),
		merged: g.State == "MERGED", closed: g.State == "CLOSED", state: checkWait}
	if len(g.Commits.Nodes) == 0 || g.Commits.Nodes[0].Commit.StatusCheckRollup == nil {
		return p, true
	}
	all := g.Commits.Nodes[0].Commit.StatusCheckRollup
	latest := map[string]int{} // a job that ran again counts once
	for _, n := range all.Contexts.Nodes {
		c := newCheck(n)
		if n.CheckSuite.WorkflowRun != nil && n.DatabaseID > 0 {
			c.url = fmt.Sprintf("%s/actions/runs/%d/job/%d", base, n.CheckSuite.WorkflowRun.DatabaseID, n.DatabaseID)
		} else {
			c.url = p.url + "/checks"
		}
		k := c.workflow + "\n" + c.event + "\n" + c.name
		if i, ok := latest[k]; !ok {
			latest[k] = len(p.checks)
			p.checks = append(p.checks, c)
		} else if c.start.IsZero() || !p.checks[i].start.IsZero() && c.start.After(p.checks[i].start) { // not started yet is newest
			p.checks[i] = c
		}
	}
	fail := false
	for _, c := range p.checks {
		switch c.state {
		case checkFail:
			fail = true
			p.done++
		case checkWork, checkWait:
			p.running = true
		default:
			p.done++
		}
	}
	if all.Contexts.TotalCount > len(all.Contexts.Nodes) { // more than we asked for: GitHub knows the total
		fail = fail || all.State == "FAILURE" || all.State == "ERROR"
		p.running = p.running || all.State == "PENDING" || all.State == "EXPECTED"
	}
	switch {
	case fail:
		p.state = checkFail
	case p.running:
		p.state = checkWork
	case len(p.checks) > 0:
		p.state = checkOK
	}
	slices.SortStableFunc(p.checks, func(a, b check) int { return checkOrder[a.state] - checkOrder[b.state] })
	return p, true
}

func newCheck(n ghCheck) check {
	if n.Typename == "StatusContext" {
		c := check{name: n.Context, start: n.CreatedAt, state: checkWork}
		switch n.State {
		case "SUCCESS":
			c.state = checkOK
		case "FAILURE", "ERROR":
			c.state = checkFail
		}
		return c
	}
	c := check{name: n.Name, start: n.StartedAt, end: n.CompletedAt}
	if r := n.CheckSuite.WorkflowRun; r != nil {
		c.workflow, c.event = r.Workflow.Name, r.Event
	}
	switch {
	case n.Status == "IN_PROGRESS":
		c.state = checkWork
	case n.Status != "COMPLETED":
		c.state = checkWait
	case n.Conclusion == "SUCCESS":
		c.state = checkOK
	case n.Conclusion == "SKIPPED" || n.Conclusion == "NEUTRAL":
		c.state = checkSkip
	default: // a job that was cancelled blocks the pull request too
		c.state, c.cancelled = checkFail, n.Conclusion == "CANCELLED"
	}
	return c
}

type prState int

const (
	prWaiting prState = iota
	prOK
	prNoTool   // gh not found
	prNoSignIn // gh is there, but not signed in
	prFailed
)

func (s prState) text() string {
	switch s {
	case prNoTool:
		return tr("GitHub CLI not found")
	case prNoSignIn:
		return tr("Not signed in to GitHub")
	case prFailed:
		return tr("Could not fetch")
	}
	return tr("Fetching")
}

type prData struct {
	open  []pull // the one that changed last comes first
	total int
	fixed *pull // the chosen one, if it exists
	asked string
}

type prClient struct {
	wanted func() bool   // is one of these metrics on a screen?
	chosen func() string // the pull request whose checks to show, or "" for the one that changed last
	fetch  func(chosen string) (prData, prState)

	mu    sync.Mutex
	busy  bool
	last  time.Time // last attempt
	at    time.Time // last successful one
	state prState
	data  prData
}

func (g *prClient) metrics(now time.Time) []Metric {
	chosen := g.chosen()
	wanted := g.wanted()
	g.mu.Lock()
	defer g.mu.Unlock()
	wait := prCalm
	if g.state == prOK && (slices.ContainsFunc(g.data.open, func(p pull) bool { return p.running }) || g.data.fixed != nil && g.data.fixed.running) {
		wait = prBusy
	}
	if g.state == prNoTool { // costs nothing, and it can be installed at any moment
		wait = 10 * time.Second
	}
	if wanted && !g.busy && (now.Sub(g.last) >= wait || g.state == prOK && g.data.asked != chosen) {
		g.busy, g.last = true, now
		go func() {
			data, state := g.fetch(chosen)
			g.mu.Lock()
			defer g.mu.Unlock()
			if state != g.state && state != prOK {
				log.Print("pull requests: ", map[prState]string{prNoTool: "gh not found", prNoSignIn: "gh is not signed in", prFailed: "no answer from GitHub"}[state])
			}
			g.busy, g.state = false, state
			if state == prOK {
				g.data, g.at = data, time.Now()
			}
		}()
	}
	if now.Sub(g.at) > prStale {
		g.data = prData{}
	}
	return prMetrics(g.data, now.Sub(g.at) <= prStale, g.state, chosen, now)
}

// show returns the pull request whose checks are on the screen.
func (d *prData) show(chosen string) *pull {
	if chosen == "" {
		if len(d.open) > 0 {
			return &d.open[0]
		}
		return nil
	}
	if i := slices.IndexFunc(d.open, func(p pull) bool { return p.id == chosen }); i >= 0 {
		return &d.open[i]
	}
	if d.fixed != nil && d.asked == chosen {
		return d.fixed
	}
	return nil
}

// clock writes a duration the same way in every language: 0:45, 2:10 or 1:02:10.
func clock(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (c *check) row(now time.Time, workflows bool) Row {
	r := Row{Name: c.name, State: c.state, Child: true, ID: lineKey(c.url), App: appGitHub}
	if workflows && c.workflow != "" {
		r.Name = c.workflow + " / " + c.name
	}
	switch {
	case c.cancelled:
		r.Sub = tr("Cancelled")
	case c.state == checkFail:
		r.Sub = tr("Failed")
	case c.state == checkWork:
		r.Sub = tr("Running")
		if !c.start.IsZero() { // whole minutes, because every change draws the list again
			r.Value = itoa(max(0, int(now.Sub(c.start).Minutes()))) + " min"
		}
	case c.state == checkWait:
		r.Sub = tr("Waiting for a machine")
	case c.state == checkSkip:
		r.Sub = tr("Skipped")
	}
	if c.state != checkSkip && !c.start.IsZero() && c.end.After(c.start) {
		r.Value = clock(c.end.Sub(c.start))
	}
	return r
}

func (p *pull) row() Row {
	r := Row{Name: p.title, State: p.state, ID: lineKey(p.url), App: appGitHub}
	var status string
	switch p.state {
	case checkFail:
		var names []string
		for _, c := range p.checks {
			if c.state == checkFail {
				names = append(names, c.name)
			}
		}
		status = tr("Failed")
		if len(names) > 0 {
			status += ": " + names[0]
		}
		if len(names) > 1 {
			status += " +" + itoa(len(names)-1)
		}
	case checkWork:
		status = tr("Running")
	case checkOK:
		status = tr("Passed")
	default:
		status = tr("No checks")
	}
	if p.merged {
		status = tr("Merged") + " · " + status
	} else if p.closed {
		status = tr("Closed") + " · " + status
	}
	r.Sub = p.repo + p.id[strings.LastIndex(p.id, "#"):] + " · " + status
	if p.running && len(p.checks) > 0 {
		r.Value = itoa(p.done) + "/" + itoa(len(p.checks))
		r.Share = num(float64(p.done) / float64(len(p.checks)))
	}
	return r
}

func prMetrics(d prData, known bool, state prState, chosen string, now time.Time) []Metric {
	const group = "GitHub"
	list := Metric{ID: "github.prs", Group: group, Label: tr("Pull requests"), Kind: "list", Empty: state.text(), Rows: []Row{}}
	checks := Metric{ID: "github.checks", Group: group, Label: tr("Checks of a pull request"), Kind: "list", Empty: state.text(), Rows: []Row{}}
	running := Metric{ID: "github.running", Group: group, Label: tr("Pull requests with running checks")}
	failed := Metric{ID: "github.failed", Group: group, Label: tr("Pull requests with failed checks"), Warn: 1, Hot: 1}
	if !known {
		if state != prWaiting {
			running.Note, failed.Note = state.text(), state.text()
		}
		return []Metric{list, checks, running, failed}
	}
	nRunning, nFailed := 0, 0
	sorted := slices.Clone(d.open)
	slices.SortStableFunc(sorted, func(a, b pull) int { return min(checkOrder[a.state], 2) - min(checkOrder[b.state], 2) })
	for _, p := range sorted {
		if p.running {
			nRunning++
		}
		if p.state == checkFail {
			nFailed++
		}
		list.Rows = append(list.Rows, p.row())
	}
	running.Value, failed.Value = num(float64(nRunning)), num(float64(nFailed))
	list.Text, list.Empty = strings.ReplaceAll(tr("{n} open"), "{n}", itoa(d.total)), tr("No open pull requests")
	switch p := d.show(chosen); {
	case p != nil:
		workflows := slices.ContainsFunc(p.checks, func(c check) bool { return c.workflow != p.checks[0].workflow })
		checks.Rows = append(checks.Rows, p.row())
		for _, c := range p.checks {
			checks.Rows = append(checks.Rows, c.row(now, workflows))
		}
	case chosen == "":
		checks.Empty = tr("No open pull requests")
	case d.asked == chosen:
		checks.Empty = tr("Pull request not found")
	default:
		checks.Empty = prWaiting.text()
	}
	return []Metric{list, checks, running, failed}
}

// link finds the address of a line that is in one of the lists now. The phone only sends the code of the line.
func (g *prClient) link(id string) (string, bool) {
	if g == nil {
		return "", false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	all := slices.Clone(g.data.open)
	if g.data.fixed != nil {
		all = append(all, *g.data.fixed)
	}
	for _, p := range all {
		if lineKey(p.url) == id {
			return p.url, true
		}
		for _, c := range p.checks {
			if lineKey(c.url) == id {
				return c.url, true
			}
		}
	}
	return "", false
}

// parsePulls also accepts an answer with errors in it: GitHub then leaves out only what it could not find.
func parsePulls(out []byte, chosen string) (prData, bool) {
	var a struct {
		Data struct {
			Viewer struct{ Login string }
			Search *struct {
				IssueCount int
				Nodes      []ghPull
			}
			Repository *struct{ PullRequest *ghPull }
		}
	}
	if json.Unmarshal(out, &a) != nil || a.Data.Viewer.Login == "" || a.Data.Search == nil {
		return prData{}, false
	}
	d := prData{total: a.Data.Search.IssueCount, asked: chosen}
	for _, n := range a.Data.Search.Nodes {
		if p, ok := newPull(n); ok {
			d.open = append(d.open, p)
		}
	}
	if r := a.Data.Repository; r != nil && r.PullRequest != nil {
		if p, ok := newPull(*r.PullRequest); ok {
			d.fixed = &p
		}
	}
	return d, true
}

func fetchPulls(chosen string) (prData, prState) {
	gh := tools.find("gh")
	if gh == "" {
		return prData{}, prNoTool
	}
	vars := map[string]any{"owner": "", "repo": "", "number": 0, "fixed": false}
	if m := rePull.FindStringSubmatch(chosen); m != nil {
		n, _ := strconv.Atoi(m[3])
		vars = map[string]any{"owner": m[1], "repo": m[2], "number": n, "fixed": true}
	}
	body, err := json.Marshal(map[string]any{"query": prQuery, "variables": vars})
	if err != nil {
		return prData{}, prFailed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, gh, "api", "graphql", "--hostname", "github.com", "--input", "-")
	c.WaitDelay = 2 * time.Second
	c.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	c.Stdin = bytes.NewReader(body)
	hide(c)
	var stderr strings.Builder
	c.Stderr = &stderr
	out, err := c.Output()
	if d, ok := parsePulls(out, chosen); ok {
		return d, prOK
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 4 || strings.Contains(stderr.String(), "HTTP 401") {
		return prData{}, prNoSignIn
	}
	return prData{}, prFailed
}

// prChoice is what the settings page needs to let you choose a pull request.
type prChoice struct {
	Setup  bool     `json:"setup"`  // gh still has to be installed or signed in
	Chosen string   `json:"chosen"` // owner/repo#12, or "" for the one that changed last
	Open   []prName `json:"open"`
}

type prName struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (g *prClient) choice() *prChoice {
	if g == nil {
		return nil
	}
	c := &prChoice{Chosen: g.chosen(), Open: []prName{}}
	g.mu.Lock()
	defer g.mu.Unlock()
	c.Setup = g.state == prNoTool || g.state == prNoSignIn
	for _, p := range g.data.open {
		c.Open = append(c.Open, prName{p.id, p.title})
	}
	if f := g.data.fixed; f != nil && f.id == c.Chosen && !slices.ContainsFunc(c.Open, func(n prName) bool { return n.ID == f.id }) {
		c.Open = append(c.Open, prName{f.id, f.title})
	}
	return c
}

func (a *App) choosePull(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil || in.ID != "" && !rePull.MatchString(in.ID) {
		http.Error(w, tr("invalid data"), http.StatusBadRequest)
		return
	}
	if err := a.cfg.setPull(in.ID); err != nil {
		http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
		return
	}
	a.sampler.remeasure()
	w.WriteHeader(http.StatusNoContent)
}
