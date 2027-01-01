package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var github = forge{id: appGitHub, name: "GitHub", cli: "gh", ref: rePull, fetch: fetchPulls, texts: func() prTexts {
	return prTexts{
		noTool: tr("GitHub CLI not found"), noSignIn: tr("Not signed in to GitHub"),
		list: tr("Pull requests"), checks: tr("Checks of a pull request"),
		running: tr("Pull requests with running checks"), failed: tr("Pull requests with failed checks"),
		none: tr("No open pull requests"), notFound: tr("Pull request not found"), noChecks: tr("No checks"),
	}
}}

const checkFields = `number title state updatedAt repository{nameWithOwner}
reviewDecision latestOpinionatedReviews(first:20,writersOnly:true){nodes{state}} commits(last:1){nodes{commit{statusCheckRollup{state contexts(first:100){totalCount nodes{
__typename
... on CheckRun{name status conclusion startedAt completedAt databaseId checkSuite{workflowRun{databaseId event workflow{name}}}}
... on StatusContext{context state createdAt}}}}}}}`

// One request costs 1 of the 5000 points that GitHub gives per hour.
const prQuery = `query($owner:String!,$repo:String!,$number:Int!,$fixed:Boolean!){
viewer{login}
search(query:"is:pr is:open archived:false author:@me sort:updated-desc",type:ISSUE,first:20){issueCount nodes{...on PullRequest{...f}}}
repository(owner:$owner,name:$repo)@include(if:$fixed){pullRequest(number:$number){...f}}}
fragment f on PullRequest{` + checkFields + `}`

// ghPull is a pull request as GitHub describes it.
type ghPull struct {
	Number                   int
	Title                    string
	State                    string
	UpdatedAt                time.Time
	Repository               struct{ NameWithOwner string }
	ReviewDecision           string                                   // empty if the repository does not require a review
	LatestOpinionatedReviews struct{ Nodes []struct{ State string } } // the last one of everyone who may approve
	Commits                  struct {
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

// approved also looks at the reviews themselves, because GitHub only decides where a review is required.
func (g *ghPull) approved() bool {
	if g.ReviewDecision != "" {
		return g.ReviewDecision == "APPROVED"
	}
	yes := false
	for _, r := range g.LatestOpinionatedReviews.Nodes {
		if r.State == "CHANGES_REQUESTED" {
			return false
		}
		yes = yes || r.State == "APPROVED"
	}
	return yes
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
		merged: g.State == "MERGED", closed: g.State == "CLOSED", approved: g.approved(), state: checkWait}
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
		c.state = checkFail
		if n.Conclusion == "CANCELLED" {
			c.why = whyCancelled
		}
	}
	return c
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
