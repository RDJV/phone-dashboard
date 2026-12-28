package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Claude Code writes a jsonl file per session and per subagent under
// ~/.claude/projects. We only read those, and only what was added since the last time.
// The format is internal and can change with any version; we skip lines we do not know.
//
// Never shown, on purpose: commands, prompts and file contents. Shown: session title,
// file name and the short description that Claude itself gives to a step.

const (
	workWindow  = 10 * time.Minute // without a new line, something no longer counts as working
	waitWindow  = 30 * time.Minute // how long a waiting session stays visible
	doneWindow  = 5 * time.Minute  // how long a finished subagent stays visible
	askDelay    = 2 * time.Minute  // how much later than the step itself the message about permission can come
	historyDays = 7
)

type ccMsg struct {
	at                      time.Time
	in, out, cacheW, cacheR int64
	model, agent, skill     string
	project                 string
}

// tokens counts what was newly processed. Tokens read from the cache are kept apart,
// because they count again at every step and would dominate the picture.
func (m *ccMsg) tokens() int64 { return m.in + m.out + m.cacheW }

type ccUse struct {
	at    time.Time
	skill string
}

type ccFile struct {
	offset  int64
	session string // id of the main session
	agent   bool   // file of a subagent
	kind    string // kind of subagent, for example "reviewer"
	desc    string // task of the subagent
	metaOK  bool

	project, title, custom string
	cwd, app               string // folder and program the session runs in
	started, last          time.Time
	finished               bool // the last turn is finished
	tool, arg              string
	tokensByID             map[string]int64
}

type claudeReader struct {
	root   string
	askDir string // here the hook records which session asked for permission; see permission.go

	mu   sync.Mutex
	busy bool
	next time.Time

	// only touched by refresh, and under mu while summarising
	files  map[string]*ccFile
	msgs   map[string]*ccMsg
	uses   map[string]ccUse
	slash  map[string]ccUse // started with /name; only counts once it turns out to be a skill
	skills map[string]bool
	asked  map[string]time.Time // session -> when it asked for permission
	shown  map[string]ccLook    // the lines in the list, by lineKey
	hidden map[string]ccLook    // the lines that would be in the list; see hide.go
	found  bool
	ready  bool
}

func claudeRoot() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "projects")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

func newClaude(root string) *claudeReader {
	return &claudeReader{root: root, askDir: askDirOf(root), files: map[string]*ccFile{}, msgs: map[string]*ccMsg{}, uses: map[string]ccUse{}, slash: map[string]ccUse{}, skills: map[string]bool{}}
}

type ccLine struct {
	Type             string    `json:"type"`
	UUID             string    `json:"uuid"`
	SessionID        string    `json:"sessionId"`
	Timestamp        time.Time `json:"timestamp"`
	Cwd              string    `json:"cwd"`
	Entrypoint       string    `json:"entrypoint"`
	IsMeta           bool      `json:"isMeta"`
	IsSidechain      bool      `json:"isSidechain"`
	AITitle          string    `json:"aiTitle"`
	CustomTitle      string    `json:"customTitle"`
	Summary          string    `json:"summary"`
	AttributionSkill string    `json:"attributionSkill"`
	AttributionAgent string    `json:"attributionAgent"`
	Message          *struct {
		ID         string          `json:"id"`
		Model      string          `json:"model"`
		StopReason string          `json:"stop_reason"`
		Content    json.RawMessage `json:"content"`
		Usage      *struct {
			In     int64 `json:"input_tokens"`
			Out    int64 `json:"output_tokens"`
			CacheW int64 `json:"cache_creation_input_tokens"`
			CacheR int64 `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type ccBlock struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Description  string `json:"description"`
		SubagentType string `json:"subagent_type"`
		Skill        string `json:"skill"`
	} `json:"input"`
}

func baseName(p string) string {
	p = strings.TrimRight(p, `/\`)
	return p[strings.LastIndexAny(p, `/\`)+1:]
}

var reSlash = regexp.MustCompile(`<command-name>/?([^<]+)</command-name>`)

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// refresh looks for files and reads new lines.
func (c *claudeReader) refresh(now time.Time) {
	since := startOfDay(now).AddDate(0, 0, 1-historyDays)
	type job struct {
		path, session string
		agent         bool
	}
	var jobs []job
	projects, err := os.ReadDir(c.root)
	found := err == nil
	recent := func(e fs.DirEntry) bool {
		i, err := e.Info()
		return err == nil && i.ModTime().After(since)
	}
	for _, p := range projects {
		if !p.IsDir() {
			continue
		}
		dir := filepath.Join(c.root, p.Name())
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			path := filepath.Join(dir, e.Name())
			switch {
			case e.IsDir() && e.Name() != "memory":
				filepath.WalkDir(filepath.Join(path, "subagents"), func(f string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), "agent-") && strings.HasSuffix(f, ".jsonl") && recent(d) {
						jobs = append(jobs, job{f, e.Name(), true})
					}
					return nil
				})
			case strings.HasSuffix(e.Name(), ".jsonl") && recent(e):
				agent := strings.HasPrefix(e.Name(), "agent-") // older versions
				s := strings.TrimSuffix(e.Name(), ".jsonl")
				if agent {
					s = ""
				}
				jobs = append(jobs, job{path, s, agent})
			}
		}
	}
	for _, j := range jobs {
		c.mu.Lock()
		f := c.files[j.path]
		if f == nil {
			f = &ccFile{session: j.session, agent: j.agent, tokensByID: map[string]int64{}}
			c.files[j.path] = f
		}
		c.mu.Unlock()
		if j.agent && !f.metaOK {
			c.readMeta(j.path, f)
		}
		c.readFile(j.path, f, since)
	}
	asked := readAsks(c.askDir, now)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = asked
	for k, m := range c.msgs {
		if m.at.Before(since) {
			delete(c.msgs, k)
		}
	}
	for k, f := range c.files {
		if f.last.Before(since) && !f.last.IsZero() {
			delete(c.files, k)
		}
	}
	c.found, c.ready = found, true
}

func (c *claudeReader) readMeta(path string, f *ccFile) {
	b, err := os.ReadFile(strings.TrimSuffix(path, ".jsonl") + ".meta.json")
	if err != nil {
		return
	}
	var m struct{ AgentType, Description string }
	if json.Unmarshal(b, &m) == nil {
		c.mu.Lock()
		f.metaOK, f.desc = true, m.Description
		if m.AgentType != "" {
			f.kind = m.AgentType
		}
		c.mu.Unlock()
	}
}

func (c *claudeReader) readFile(path string, f *ccFile, since time.Time) {
	fh, err := os.Open(path)
	if err != nil {
		return
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil || st.Size() == f.offset {
		return
	}
	if st.Size() < f.offset {
		f.offset = 0 // rewritten; duplicate messages are dropped by id
	}
	if _, err := fh.Seek(f.offset, io.SeekStart); err != nil {
		return
	}
	r := bufio.NewReaderSize(fh, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return // we read half a last line the next time
		}
		f.offset += int64(len(line))
		var l ccLine
		if json.Unmarshal(line, &l) != nil {
			continue
		}
		c.mu.Lock()
		c.apply(f, &l, since)
		c.mu.Unlock()
	}
}

func (c *claudeReader) apply(f *ccFile, l *ccLine, since time.Time) {
	switch {
	case l.CustomTitle != "":
		f.custom = l.CustomTitle
	case l.AITitle != "":
		f.title = l.AITitle
	case l.Type == "summary" && l.Summary != "" && f.title == "":
		f.title = l.Summary
	}
	if l.Message == nil || (l.Type != "user" && l.Type != "assistant") {
		return
	}
	if f.session == "" {
		f.session = l.SessionID
	}
	if f.project == "" && l.Cwd != "" {
		f.project, f.cwd = baseName(l.Cwd), l.Cwd
	}
	if l.Entrypoint != "" {
		f.app = appOf(l.Entrypoint) // the last one counts: you can continue a session elsewhere
	}
	if f.started.IsZero() {
		f.started = l.Timestamp
	}
	own := f.agent || !l.IsSidechain // old versions put subagents in the same file
	if l.Type == "user" {
		c.applyUser(f, l, own)
		return
	}
	if l.AttributionAgent != "" && f.agent {
		f.kind = l.AttributionAgent
	}
	if l.AttributionSkill != "" {
		c.skills[l.AttributionSkill] = true
	}
	id := l.Message.ID
	if id == "" {
		id = l.UUID
	}
	if u := l.Message.Usage; u != nil && l.Message.Model != "<synthetic>" {
		// One answer is spread over several lines with the same id; the last one counts.
		m := c.msgs[id]
		if m == nil {
			m = &ccMsg{at: l.Timestamp, project: f.project}
			switch {
			case f.agent:
				m.agent = f.kind
				if m.agent == "" {
					m.agent = "subagent"
				}
			case l.IsSidechain:
				m.agent = "subagent"
			}
			if !l.Timestamp.Before(since) {
				c.msgs[id] = m
			}
		}
		m.in, m.out, m.cacheW, m.cacheR, m.model = u.In, u.Out, u.CacheW, u.CacheR, l.Message.Model
		if l.AttributionSkill != "" {
			m.skill = l.AttributionSkill
		}
		f.tokensByID[id] = m.tokens()
	}
	var blocks []ccBlock
	json.Unmarshal(l.Message.Content, &blocks)
	for _, b := range blocks {
		if b.Type == "tool_use" && b.Name == "Skill" && b.Input.Skill != "" {
			c.skills[b.Input.Skill] = true
			c.uses[b.ID] = ccUse{l.Timestamp, b.Input.Skill}
		}
		if !own {
			continue
		}
		f.tool, f.arg = b.Type, ""
		if b.Type == "tool_use" {
			f.tool = b.Name
			switch b.Name {
			case "Bash", "PowerShell":
				f.arg = b.Input.Description
			case "Agent", "Task":
				f.arg = b.Input.SubagentType
			case "Skill":
				f.arg = b.Input.Skill
			default:
				f.arg = baseName(b.Input.FilePath + b.Input.NotebookPath)
			}
		}
	}
	if own {
		f.last = l.Timestamp
		s := l.Message.StopReason
		f.finished = s != "" && s != "tool_use" && s != "pause_turn"
	}
}

func (c *claudeReader) applyUser(f *ccFile, l *ccLine, own bool) {
	raw := bytes.TrimSpace(l.Message.Content)
	if len(raw) < 4000 {
		if m := reSlash.FindSubmatch(raw); m != nil {
			c.slash[l.UUID] = ccUse{l.Timestamp, strings.TrimSpace(string(m[1]))}
			return
		}
		if bytes.Contains(raw, []byte("[Request interrupted by user")) {
			if own {
				f.last, f.finished = l.Timestamp, true
			}
			return
		}
	}
	if !own || l.IsMeta || bytes.Contains(raw[:min(len(raw), 40)], []byte("<local-command")) {
		return
	}
	f.last, f.finished, f.tool, f.arg = l.Timestamp, false, "thinking", ""
}

func (f *ccFile) activity() string {
	with := func(verb string) string {
		if f.arg == "" {
			return verb
		}
		return verb + " " + f.arg
	}
	switch f.tool {
	case "Edit", "MultiEdit", "Write", "NotebookEdit":
		return with(tr("Editing"))
	case "Read":
		return with(tr("Reading"))
	case "Bash", "PowerShell":
		if f.arg != "" {
			return f.arg
		}
		return tr("Running a command")
	case "Grep", "Glob", "LS", "LSP", "ToolSearch":
		return tr("Searching the code")
	case "WebSearch", "WebFetch":
		return tr("Searching the web")
	case "Agent", "Task":
		return with(tr("Delegating to"))
	case "Skill":
		return with(tr("Using skill"))
	case "AskUserQuestion", "ExitPlanMode":
		return tr("Has a question for you")
	case "TodoWrite", "TaskCreate", "TaskUpdate":
		return tr("Updating the plan")
	case "text":
		return tr("Writing a reply")
	case "", "thinking", "redacted_thinking":
		return tr("Thinking")
	}
	if p := strings.Split(f.tool, "__"); len(p) >= 3 && p[0] == "mcp" {
		return tr("Using ") + strings.ReplaceAll(p[1], "_", " ")
	}
	return tr("Using ") + f.tool
}

func (f *ccFile) tokens() (n int64) {
	for _, v := range f.tokensByID {
		n += v
	}
	return
}

var reDate = regexp.MustCompile(`^\d{6,}$`)

// modelName turns "claude-opus-5-5-20260101" into the name "Opus 5.5".
func modelName(m string) string {
	var name, num []string
	for _, p := range strings.Split(strings.TrimPrefix(m, "claude-"), "-") {
		p, _, _ = strings.Cut(p, "[")
		switch {
		case p == "" || reDate.MatchString(p):
		case p[0] >= '0' && p[0] <= '9':
			num = append(num, p)
		default:
			name = append(name, strings.ToUpper(p[:1])+p[1:])
		}
	}
	return strings.TrimSpace(strings.Join(name, " ") + " " + strings.Join(num, "."))
}

type tally struct {
	name   string
	tokens int64
	count  int
	models map[string]int64
}

func top(m map[string]*tally, less func(a, b *tally) bool) []*tally {
	var out []*tally
	for _, t := range m {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if less(out[i], out[j]) != less(out[j], out[i]) {
			return less(out[i], out[j])
		}
		return out[i].name < out[j].name
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

func byTokens(a, b *tally) bool { return a.tokens > b.tokens }

func (c *claudeReader) metrics(now time.Time) []Metric {
	if c.root == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.busy && now.After(c.next) {
		c.busy = true
		go func() {
			c.refresh(time.Now())
			c.mu.Lock()
			c.busy, c.next = false, time.Now().Add(3*time.Second)
			c.mu.Unlock()
		}()
	}
	if !c.ready || !c.found {
		return nil
	}
	return c.summarize(now)
}

func (c *claudeReader) summarize(now time.Time) []Metric {
	const group = "Claude Code"
	today := startOfDay(now)
	agents, models, projects, skills := map[string]*tally{}, map[string]*tally{}, map[string]*tally{}, map[string]*tally{}
	add := func(m map[string]*tally, name string) *tally {
		if m[name] == nil {
			m[name] = &tally{name: name, models: map[string]int64{}}
		}
		return m[name]
	}
	var day, week, out, cache int64
	mainName := tr("Main session")
	for _, m := range c.msgs {
		n := m.tokens()
		week += n
		if m.at.Before(today) {
			continue
		}
		day += n
		out += m.out
		cache += m.cacheR
		name := m.agent
		if name == "" {
			name = mainName
		}
		a := add(agents, name)
		a.tokens += n
		a.models[modelName(m.model)] += n
		add(models, modelName(m.model)).tokens += n
		if m.project != "" {
			add(projects, m.project).tokens += n
		}
		if m.skill != "" {
			add(skills, m.skill).tokens += n
		}
	}
	for _, u := range c.uses {
		if !u.at.Before(today) {
			add(skills, u.skill).count++
		}
	}
	for _, u := range c.slash {
		if !u.at.Before(today) && c.skills[u.skill] {
			add(skills, u.skill).count++
		}
	}
	for _, f := range c.files {
		if f.agent && !f.started.Before(today) {
			k := f.kind
			if k == "" {
				k = "subagent"
			}
			add(agents, k).count++
		}
	}

	bars := func(ts []*tally, sub func(*tally) string) []Row {
		rows := []Row{}
		for _, t := range ts {
			if t.tokens == 0 {
				continue
			}
			rows = append(rows, Row{Name: t.name, Sub: sub(t), Value: fmtTokens(t.tokens), Share: num(float64(t.tokens) / float64(max(ts[0].tokens, 1)))})
		}
		return rows
	}
	none := func(*tally) string { return "" }
	agentSub := func(t *tally) string {
		var ms []string
		for m := range t.models {
			ms = append(ms, m)
		}
		sort.Slice(ms, func(i, j int) bool { return t.models[ms[i]] > t.models[ms[j]] })
		s := strings.Join(ms[:min(len(ms), 2)], ", ")
		if t.count > 0 {
			s += " · " + itoa(t.count) + "×"
		}
		return s
	}
	skillRows := []Row{}
	st := top(skills, func(a, b *tally) bool {
		if a.count != b.count {
			return a.count > b.count
		}
		return a.tokens > b.tokens
	})
	for _, t := range st {
		r := Row{Name: t.name, Value: itoa(t.count) + "×", Share: num(float64(t.count) / float64(max(st[0].count, 1)))}
		if t.tokens > 0 {
			r.Sub = fmtTokens(t.tokens) + " tokens"
		}
		skillRows = append(skillRows, r)
	}
	live, nSessions, nAgents := c.live(now)

	count := func(id, label string, v float64) Metric {
		return Metric{ID: id, Group: group, Label: label, Value: num(v)}
	}
	tok := func(id, label string, v int64) Metric {
		return Metric{ID: id, Group: group, Label: label, Unit: "tokens", Value: num(float64(v))}
	}
	list := func(id, label, text, empty string, rows []Row) Metric {
		return Metric{ID: id, Group: group, Label: label, Kind: "list", Text: text, Empty: empty, Rows: rows}
	}
	nothing := tr("Nothing used today yet")
	who := list("claude.live", tr("Who is working on what"), itoa(nSessions+nAgents)+tr(" working"), tr("No active sessions"), live)
	who.Hidden = len(c.hidden)
	return []Metric{
		who,
		list("claude.agents", tr("Tokens by agent"), tr("today"), nothing, bars(top(agents, byTokens), agentSub)),
		list("claude.skills", tr("Skills"), tr("today"), tr("No skills used today yet"), skillRows),
		list("claude.models", tr("Tokens by model"), tr("today"), nothing, bars(top(models, byTokens), none)),
		list("claude.projects", tr("Tokens by project"), tr("today"), nothing, bars(top(projects, byTokens), none)),
		tok("claude.today", tr("Tokens today"), day),
		tok("claude.output", tr("Output today"), out),
		tok("claude.cache", tr("From cache today"), cache),
		tok("claude.week", tr("Tokens 7 days"), week),
		count("claude.nagents", tr("Subagents working"), float64(nAgents)),
		count("claude.nsessions", tr("Sessions working"), float64(nSessions)),
	}
}

// openable finds a session that is in the list now and that can be opened.
func (c *claudeReader) openable(id string) (app, dir string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rows, _, _ := c.live(time.Now())
	for _, r := range rows {
		if r.App == "" || r.ID != id {
			continue
		}
		var last time.Time
		for _, f := range c.files {
			if !f.agent && f.session == id && f.last.After(last) {
				app, dir, last = f.app, f.cwd, f.last
			}
		}
		return app, dir, app != ""
	}
	return "", "", false
}

// permission reports whether a session is still waiting for permission, and since when. The hook only tells
// that Claude asked. We see the answer at the first new line of whoever asked: the session itself or a
// subagent. So if you approve something that takes long, the message stays until it is done.
func (c *claudeReader) permission(session string, files []*ccFile, now time.Time) (time.Time, bool) {
	at, ok := c.asked[session]
	return at, ok && now.Sub(at) < waitWindow && slices.ContainsFunc(files, func(f *ccFile) bool {
		after := at.Sub(f.last)
		return !f.finished && after >= 0 && after < askDelay && f.tool != "Agent" && f.tool != "Task"
	})
}

// stateOrder puts what needs an answer at the top, so that it is also visible on a full screen.
var stateOrder = map[string]int{"ask": 0, "work": 1, "wait": 2}

// live makes the list of sessions with their subagents below them, without the lines that are hidden.
func (c *claudeReader) live(now time.Time) (rows []Row, sessions, agents int) {
	rows = []Row{}
	kids := map[string][]*ccFile{}
	mains := map[string]*ccFile{}
	paths := map[*ccFile]string{}
	for path, f := range c.files {
		if f.last.IsZero() {
			continue
		}
		if f.agent {
			kids[f.session] = append(kids[f.session], f)
			paths[f] = path
		} else if o := mains[f.session]; o == nil || f.last.After(o.last) {
			mains[f.session] = f
		}
	}
	working := func(f *ccFile) bool { return !f.finished && now.Sub(f.last) < workWindow }
	type item struct {
		f     *ccFile
		kids  []*ccFile
		state string
		at    time.Time
		perm  bool // waiting for permission
	}
	var items []item
	for id, f := range mains {
		it := item{f: f, at: f.last}
		busy := working(f)
		for _, k := range kids[id] {
			if working(k) {
				agents++
				busy = true
			} else if !k.finished || now.Sub(k.last) > doneWindow {
				continue
			}
			if k.last.After(it.at) {
				it.at = k.last
			}
			it.kids = append(it.kids, k)
		}
		question := !f.finished && (f.tool == "AskUserQuestion" || f.tool == "ExitPlanMode")
		asked, perm := c.permission(id, append([]*ccFile{f}, kids[id]...), now)
		switch {
		case question && now.Sub(f.last) < waitWindow:
			it.state, it.at = "ask", f.last
		case question:
			continue
		case perm:
			it.state, it.at, it.perm = "ask", asked, true
		case busy:
			it.state = "work"
			sessions++
		case f.finished && now.Sub(f.last) < waitWindow:
			it.state = "wait"
		default:
			continue
		}
		sort.Slice(it.kids, func(i, j int) bool {
			if a, b := working(it.kids[i]), working(it.kids[j]); a != b {
				return a
			}
			return it.kids[i].started.Before(it.kids[j].started)
		})
		items = append(items, it)
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.state != b.state {
			return stateOrder[a.state] < stateOrder[b.state]
		}
		if a.state == "ask" { // whoever has waited longest first
			return a.at.Before(b.at)
		}
		return a.at.After(b.at)
	})
	join := func(a, b string) string {
		if a == "" || b == "" {
			return a + b
		}
		return a + " · " + b
	}
	shown, hidden := map[string]ccLook{}, map[string]ccLook{}
	show := func(key string, look ccLook) bool {
		if c.staysHidden(key, look) {
			hidden[key] = look
			return false
		}
		shown[key] = look
		return true
	}
	for _, it := range items {
		f := it.f
		key := lineKey(f.session)
		if !show(key, ccLook{it.state, it.at}) {
			continue
		}
		act := f.activity()
		switch {
		case it.perm:
			act = tr("Asks for permission")
		case it.state == "wait":
			act = tr("Waiting for you")
		case f.finished:
			act = tr("Waiting for subagents")
		}
		title := f.custom
		if title == "" {
			title = f.title
		}
		name := title
		sub := join(f.project, act)
		if name == "" {
			name, sub = f.project, act
		}
		main := Row{Key: key, Name: name, Sub: sub, Value: fmtTokens(f.tokens()), State: it.state}
		if f.app != "" && reSession.MatchString(f.session) {
			main.ID, main.App = f.session, f.app
		}
		if it.state == "ask" {
			main.Asked = it.at.UnixMilli()
		}
		rows = append(rows, main)
		for _, k := range it.kids {
			kind := k.kind
			if kind == "" {
				kind = "subagent"
			}
			r := Row{Key: lineKey(paths[k]), Name: kind, Sub: join(k.desc, k.activity()), Value: fmtTokens(k.tokens()), State: "work", Child: true, ID: main.ID, App: main.App}
			if !working(k) {
				r.State, r.Sub = "done", join(k.desc, tr("Done"))
			}
			if show(r.Key, ccLook{r.State, k.last}) {
				rows = append(rows, r)
			}
		}
	}
	c.shown, c.hidden = shown, hidden
	return
}

// status is "ok", "missing" or "" while the first read is still going on.
func (c *claudeReader) status() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case !c.ready:
		return ""
	case c.found:
		return "ok"
	}
	return "missing"
}
