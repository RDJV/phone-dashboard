package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// The open pull requests of the user and their checks, from GitHub (github.go) and GitLab (gitlab.go), where they are
// called merge requests and pipelines. We ask for them with the command of the service itself, gh or glab. That handles
// signing in; we do not read any credentials.
const (
	prBusy  = 30 * time.Second // how often to ask while a check is running
	prCalm  = 2 * time.Minute
	prStale = 15 * time.Minute // without an answer, what we know is no longer shown after this
)

// The states of a check and of a pull request are also those of its line on the screen.
const (
	checkFail = "fail"
	checkWork = "work"
	checkWait = "idle" // waits for a machine
	checkOK   = "ok"
	checkSkip = "done"
)

// Why a check or a pull request is in its state, if the state alone does not tell.
type why int

const (
	whyNone why = iota
	whyCancelled
	whyAllowed   // failed, but it may
	whyManual    // someone has to start it
	whyScheduled // starts at a set time
	whyEarlier   // other jobs come first
	whySkipped
)

func (w why) text() string {
	switch w {
	case whyCancelled:
		return tr("Cancelled")
	case whyAllowed:
		return tr("Failed, but allowed")
	case whyManual:
		return tr("Waiting for someone to start it")
	case whyScheduled:
		return tr("Scheduled")
	case whyEarlier:
		return tr("Waiting for earlier jobs")
	case whySkipped:
		return tr("Skipped")
	}
	return ""
}

var checkOrder = map[string]int{checkFail: 0, checkWork: 1, checkWait: 2, checkOK: 3, checkSkip: 4}

type check struct {
	name, workflow, event string
	state                 string
	why                   why
	start, end            time.Time
	url                   string
}

type pull struct {
	id, repo, title, url string // id is owner/repo#12 or group/project!12, repo only the last part
	merged, closed       bool
	approved             bool
	checks               []check
	state                string // fail, work, ok, or idle without checks or when they do not run by themselves
	why                  why
	running              bool // also when something has already failed
	done                 int
}

// forge is a service that has pull requests.
type forge struct {
	id    string // the first part of the ids of its metrics, and the app of its lines
	name  string
	cli   string
	ref   *regexp.Regexp // what the id of a pull request looks like
	fetch func(chosen string) (prData, prState)
	texts func() prTexts
}

// prTexts are the texts that differ per service, in the current language.
type prTexts struct {
	noTool, noSignIn              string
	list, checks, running, failed string // names of the metrics
	none, notFound, noChecks      string
}

var forges = []*forge{&github, &gitlab}

func forgeByID(id string) *forge {
	if i := slices.IndexFunc(forges, func(f *forge) bool { return f.id == id }); i >= 0 {
		return forges[i]
	}
	return nil
}

type prState int

const (
	prWaiting prState = iota
	prOK
	prNoTool   // the command is not found
	prNoSignIn // it is there, but not signed in
	prFailed
)

func (s prState) text(x prTexts) string {
	switch s {
	case prNoTool:
		return x.noTool
	case prNoSignIn:
		return x.noSignIn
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
	host  string // the server, if there can be more than one; also known when we got no answer
}

type prClient struct {
	forge  *forge
	wanted func() bool   // is one of these metrics on a screen?
	chosen func() string // the pull request whose checks to show, or "" for the one that changed last

	mu    sync.Mutex
	busy  bool
	last  time.Time // last attempt
	at    time.Time // last successful one
	state prState
	host  string
	data  prData
}

func newPRClient(f *forge, cfg *Config) *prClient {
	return &prClient{forge: f, wanted: func() bool { return cfg.uses(f.id + ".") }, chosen: func() string { return cfg.pull(f.id) }}
}

// pullLink finds the service and the address of a line that is in one of the lists now.
func (s *Sampler) pullLink(id string) (app, url string, ok bool) {
	for _, g := range s.pulls {
		if url, ok := g.link(id); ok {
			return g.forge.id, url, true
		}
	}
	return "", "", false
}

// pullChoices is what the settings page needs, per service.
func (s *Sampler) pullChoices() map[string]*prChoice {
	all := map[string]*prChoice{}
	for _, g := range s.pulls {
		all[g.forge.id] = g.choice()
	}
	return all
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
			data, state := g.forge.fetch(chosen)
			g.mu.Lock()
			defer g.mu.Unlock()
			if state != g.state && state != prOK {
				log.Print(g.forge.name, ": ", map[prState]string{prNoTool: g.forge.cli + " not found", prNoSignIn: g.forge.cli + " is not signed in", prFailed: "no usable answer"}[state])
			}
			g.busy, g.state, g.host = false, state, data.host
			if state == prOK {
				g.data, g.at = data, time.Now()
			}
		}()
	}
	if now.Sub(g.at) > prStale {
		g.data = prData{}
	}
	return prMetrics(g.forge, g.data, now.Sub(g.at) <= prStale, g.state, chosen, now)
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

func (c *check) row(f *forge, now time.Time, workflows bool) Row {
	r := Row{Name: c.name, State: c.state, Child: true, ID: lineKey(c.url), App: f.id}
	if workflows && c.workflow != "" {
		r.Name = c.workflow + " / " + c.name
	}
	switch {
	case c.why != whyNone:
		r.Sub = c.why.text()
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

func (p *pull) row(f *forge) Row {
	r := Row{Name: p.title, State: p.state, ID: lineKey(p.url), App: f.id}
	var status string
	switch {
	case p.why != whyNone:
		status = p.why.text()
	case p.state == checkFail:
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
	case p.state == checkWork:
		status = tr("Running")
	case p.state == checkOK:
		status = tr("Passed")
	default:
		status = f.texts().noChecks
	}
	if p.merged {
		status = tr("Merged") + " · " + status
	} else if p.closed {
		status = tr("Closed") + " · " + status
	}
	if p.approved && !p.merged && !p.closed {
		r.Good = tr("Approved")
	}
	r.Sub = p.repo + p.id[strings.LastIndexAny(p.id, "#!"):] + " · " + status
	if p.running && len(p.checks) > 0 {
		r.Value = itoa(p.done) + "/" + itoa(len(p.checks))
		r.Share = num(float64(p.done) / float64(len(p.checks)))
	}
	return r
}

func prMetrics(f *forge, d prData, known bool, state prState, chosen string, now time.Time) []Metric {
	x := f.texts()
	list := Metric{ID: f.id + ".prs", Group: f.name, Label: x.list, Kind: "list", Empty: state.text(x), Rows: []Row{}}
	checks := Metric{ID: f.id + ".checks", Group: f.name, Label: x.checks, Kind: "list", Empty: state.text(x), Rows: []Row{}}
	running := Metric{ID: f.id + ".running", Group: f.name, Label: x.running}
	failed := Metric{ID: f.id + ".failed", Group: f.name, Label: x.failed, Warn: 1, Hot: 1}
	if !known {
		if state != prWaiting {
			running.Note, failed.Note = state.text(x), state.text(x)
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
		list.Rows = append(list.Rows, p.row(f))
	}
	running.Value, failed.Value = num(float64(nRunning)), num(float64(nFailed))
	list.Text, list.Empty = strings.ReplaceAll(tr("{n} open"), "{n}", itoa(d.total)), x.none
	switch p := d.show(chosen); {
	case p != nil:
		workflows := slices.ContainsFunc(p.checks, func(c check) bool { return c.workflow != p.checks[0].workflow })
		checks.Rows = append(checks.Rows, p.row(f))
		for _, c := range p.checks {
			checks.Rows = append(checks.Rows, c.row(f, now, workflows))
		}
	case chosen == "":
		checks.Empty = x.none
	case d.asked == chosen:
		checks.Empty = x.notFound
	default:
		checks.Empty = prWaiting.text(x)
	}
	return []Metric{list, checks, running, failed}
}

// link finds the address of a line that is in one of the lists now. The phone only sends the code of the line.
func (g *prClient) link(id string) (string, bool) {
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

// prChoice is what the settings page needs to let you choose a pull request.
type prChoice struct {
	Setup  bool     `json:"setup"`  // the command still has to be installed or signed in
	Host   string   `json:"host"`   // the server, if there can be more than one
	Chosen string   `json:"chosen"` // id of the pull request, or "" for the one that changed last
	Open   []prName `json:"open"`
}

type prName struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func (g *prClient) choice() *prChoice {
	c := &prChoice{Chosen: g.chosen(), Open: []prName{}}
	g.mu.Lock()
	defer g.mu.Unlock()
	c.Host = g.host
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
	f := forgeByID(r.PathValue("forge"))
	if f == nil {
		http.NotFound(w, r)
		return
	}
	var in struct{ ID string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil || in.ID != "" && !f.ref.MatchString(in.ID) {
		http.Error(w, tr("invalid data"), http.StatusBadRequest)
		return
	}
	if err := a.cfg.setPull(f.id, in.ID); err != nil {
		http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
		return
	}
	a.sampler.remeasure()
	w.WriteHeader(http.StatusNoContent)
}
