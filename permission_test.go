package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	s1 = "11111111-1111-1111-1111-111111111111"
	s2 = "22222222-2222-2222-2222-222222222222"
	s3 = "33333333-3333-3333-3333-333333333333"
)

// Whoever needs you is at the top, and only for as long as that is true.
func TestAsk(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	file := func(session, tool string, finished bool, last time.Duration) *ccFile {
		return &ccFile{session: session, title: session[:1], project: "p", app: appVSCode, tool: tool, finished: finished, last: ago(last)}
	}
	agent := func(session, tool string, last time.Duration) *ccFile {
		f := file(session, tool, false, last)
		f.agent = true
		return f
	}
	for name, x := range map[string]struct {
		files []*ccFile
		asked map[string]time.Time
		want  string // per session: title, state and what it does
	}{
		"question above work, done at the bottom": {[]*ccFile{file(s1, "Edit", false, time.Second), file(s2, "AskUserQuestion", false, 5*time.Minute), file(s3, "text", true, time.Second)}, nil,
			"2 ask Has a question for you, 1 work Editing, 3 wait Waiting for you"},
		"longest waiting question first": {[]*ccFile{file(s1, "AskUserQuestion", false, time.Minute), file(s2, "ExitPlanMode", false, 5*time.Minute)}, nil,
			"2 ask Has a question for you, 1 ask Has a question for you"},
		"interrupted question is no question": {[]*ccFile{file(s1, "AskUserQuestion", true, time.Minute)}, nil, "1 wait Waiting for you"},
		"asks for permission":                 {[]*ccFile{file(s1, "Bash", false, 66*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 ask Asks for permission"},
		"stays after ten minutes":             {[]*ccFile{file(s1, "Bash", false, 20*time.Minute)}, map[string]time.Time{s1: ago(19 * time.Minute)}, "1 ask Asks for permission"},
		"answer given":                        {[]*ccFile{file(s1, "Bash", false, 10*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 work Running a command"},
		"subagent asks":                       {[]*ccFile{file(s1, "Agent", false, 5*time.Minute), agent(s1, "Bash", 66*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 ask Asks for permission"},
		"subagent got an answer":              {[]*ccFile{file(s1, "Agent", false, 90*time.Second), agent(s1, "Bash", 10*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 work Delegating to"},
		"old interrupted subagent":            {[]*ccFile{file(s1, "Edit", false, time.Second), agent(s1, "Bash", time.Hour)}, map[string]time.Time{s1: ago(time.Minute)}, "1 work Editing"},
		"message of another session":          {[]*ccFile{file(s1, "Bash", false, 66*time.Second)}, map[string]time.Time{s2: ago(time.Minute)}, "1 work Running a command"},
		"message is too old":                  {[]*ccFile{file(s1, "Bash", false, 41*time.Minute)}, map[string]time.Time{s1: ago(40 * time.Minute)}, ""},
	} {
		c := newClaude("")
		c.asked = x.asked
		for i, f := range x.files {
			c.files[fmt.Sprint(i)] = f
		}
		var got []string
		rows, working, _ := c.live(now)
		n := 0
		for _, r := range rows {
			if r.Child {
				continue
			}
			got = append(got, r.Name+" "+r.State+" "+strings.TrimPrefix(r.Sub, "p · "))
			if r.State == "work" {
				n++
			}
			if (r.Asked != 0) != (r.State == "ask") {
				t.Errorf("%s: time of the question is %d with %s", name, r.Asked, r.State)
			}
		}
		if s := strings.Join(got, ", "); s != x.want {
			t.Errorf("%s:\n got  %s\n want %s", name, s, x.want)
		}
		if n != working {
			t.Errorf("%s: %d sessions working, want %d", name, working, n)
		}
	}
}

func TestSaveAsk(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	dir := filepath.Join(t.TempDir(), "app")
	in := func(session, kind string) *strings.Reader {
		b, _ := json.Marshal(map[string]string{"session_id": session, "notification_type": kind, "message": "SECRET", "cwd": "SECRET"})
		return strings.NewReader(string(b))
	}
	if err := saveAsk(in(s1, askType), dir, now); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, s1))
	if strings.Contains(string(b), "SECRET") {
		t.Error("more was stored than the time: ", string(b))
	}
	if err := saveAsk(in(s2, "idle_prompt"), dir, now); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", "..", "../" + s3, s3 + "/x", `..\` + s3} {
		if saveAsk(in(bad, askType), dir, now) == nil {
			t.Errorf("session id %q was accepted", bad)
		}
	}
	if saveAsk(strings.NewReader("no json"), dir, now) == nil {
		t.Error("unreadable input was accepted")
	}
	os.WriteFile(filepath.Join(dir, s3), []byte("half"), 0o600)
	os.WriteFile(filepath.Join(dir, "something else"), []byte(now.Format(time.RFC3339Nano)), 0o600)
	if got := readAsks(dir, now.Add(time.Minute)); len(got) != 1 || !got[s1].Equal(now) {
		t.Errorf("read: %v", got)
	}
	if got := readAsks(dir, now.Add(waitWindow)); len(got) != 0 {
		t.Errorf("too old, but read anyway: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, s1)); err == nil {
		t.Error("an old message is left behind")
	}
	if got := readAsks(filepath.Join(dir, "does not exist"), now); len(got) != 0 {
		t.Error(got)
	}
}

// The hook and the reader together, as it really runs.
func TestAskFromHook(t *testing.T) {
	now := time.Now()
	base := t.TempDir()
	root := filepath.Join(base, "projects")
	os.MkdirAll(filepath.Join(root, "p"), 0o755)
	line := fmt.Sprintf(`{"type":"assistant","sessionId":"%s","timestamp":"%s","cwd":"/code/webshop","message":{"id":"m","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t","name":"Bash","input":{"command":"SECRET"}}]}}`+"\n",
		s1, now.Add(-6*time.Second).UTC().Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(root, "p", s1+".jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	c := newClaude(root)
	state := func() string {
		c.refresh(now)
		rows, _, _ := c.live(now)
		if len(rows) != 1 {
			t.Fatalf("%+v", rows)
		}
		return rows[0].State
	}
	if s := state(); s != "work" {
		t.Error("without message:", s)
	}
	if err := saveAsk(strings.NewReader(`{"session_id":"`+s1+`","notification_type":"permission_prompt"}`), askDirOf(root), now); err != nil {
		t.Fatal(err)
	}
	if s := state(); s != "ask" {
		t.Error("with message:", s)
	}
}

const otherSettings = `{
  "model": "opus",
  "env": {"B": "a && b <c>", "A": "é"},
  "hooks": {
    "Stop": [{"hooks": [{"type": "command", "command": "echo done"}]}],
    "Notification": [{"matcher": "", "hooks": [{"type": "command", "command": "ping"}]}]
  },
  "big": 12345678901234567890
}
`

func TestWithHook(t *testing.T) {
	entry := &hookEntry{"command", `C:\My folder\phone & dashboard.exe`, []string{askCommand, `C:\x`}, true, 10}
	indent := func(s string) string {
		b, err := withHook([]byte(s), entry)
		if err != nil {
			t.Fatal(err)
		}
		if b, err = withHook(b, nil); err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// On and off again gives the same contents, in the same order.
	compact := func(s string) string { return strings.NewReplacer(" ", "", "\n", "").Replace(s) }
	for _, s := range []string{otherSettings, "{}", "{}\n", `{"hooks":{}}`, `{"b":1,"a":[{"z":null,"y":1.50}]}`} {
		want := compact(s)
		if s == `{"hooks":{}}` {
			want = "{}"
		}
		if got := indent(s); compact(got) != want || strings.HasSuffix(got, "\n") != strings.HasSuffix(s, "\n") {
			t.Errorf("on and off:\n%s\nwas\n%s", got, s)
		}
	}
	on, _ := withHook([]byte(otherSettings), entry)
	for _, want := range []string{`"a && b <c>"`, "12345678901234567890", `"echo done"`, `"ping"`, `"matcher": "permission_prompt"`, `phone & dashboard.exe`, `"async": true`} {
		if !strings.Contains(string(on), want) {
			t.Errorf("lacks %s in\n%s", want, on)
		}
	}
	if again, _ := withHook(on, entry); string(again) != string(on) {
		t.Errorf("turning it on twice gives something else:\n%s", again)
	}
	// If nothing of ours is in there, the file stays the same to the letter.
	if b, err := withHook([]byte(otherSettings), nil); err != nil || string(b) != otherSettings {
		t.Errorf("turning off without a hook: %v\n%s", err, b)
	}
	// Someone else's hook in the same group stays.
	mixed := fmt.Sprintf(`{"hooks":{"Notification":[{"hooks":[{"command":"own"},{"command":"old","args":["%s","x"]}]}]}}`, askCommand)
	if b, err := withHook([]byte(mixed), nil); err != nil || compact(string(b)) != `{"hooks":{"Notification":[{"hooks":[{"command":"own"}]}]}}` {
		t.Errorf("shared group: %v\n%s", err, b)
	}
	for _, bad := range []string{"{", "[]", `{"a":1} x`, `{"hooks":[]}`, `{"hooks":{"Notification":{}}}`, `{"hooks":{"Notification":[1]}}`, `{"a":1,}`, "// explanation\n{}"} {
		if b, err := withHook([]byte(bad), entry); err == nil {
			t.Errorf("%s was accepted: %s", bad, b)
		}
	}
}

func TestClaudeHook(t *testing.T) {
	a, _, _ := localApp(t)
	base := t.TempDir()
	h := newClaudeHook(filepath.Join(base, "projects"))
	a.hook = h
	srv := newServer(a.settingsRoutes()).Handler
	do := func(method string) int { return ask(srv, method, "localhost:8790", "/api/claude/hook", "1").Code }
	read := func() string { b, _ := os.ReadFile(h.file); return string(b) }

	if do("DELETE") != http.StatusNoContent || read() != "" {
		t.Error("turning it off should not create a file")
	}
	if do("POST") != http.StatusNoContent {
		t.Fatal("turning it on without an existing file fails")
	}
	if c, on := h.on(); !on || c != h.self {
		t.Errorf("is not on: %q %v", c, on)
	}
	if !strings.Contains(ask(srv, "GET", "localhost:8790", "/api/state", "").Body.String(), `"claudeHook":true`) {
		t.Error("the settings page does not see the hook")
	}

	// The program was moved: only change it if the old one is no longer there.
	self := h.self
	h.self = filepath.Join(base, "new.exe")
	if err := h.repair(); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.on(); c != self {
		t.Error("the old program still exists, so it should stay: ", c)
	}
	b, _ := json.Marshal(self)
	os.WriteFile(h.file, []byte(strings.Replace(read(), string(b), `"/gone/old"`, 1)), 0o600)
	if err := h.repair(); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.on(); c != h.self {
		t.Error("path not updated: ", c)
	}

	os.MkdirAll(h.dir, 0o700)
	if do("DELETE") != http.StatusNoContent || strings.TrimSpace(read()) != "{}" {
		t.Errorf("turning off: %s", read())
	}
	if _, err := os.Stat(h.dir); err == nil {
		t.Error("the folder with messages is left behind")
	}
	if err := h.repair(); err != nil || strings.TrimSpace(read()) != "{}" {
		t.Error("repairing turns the hook on by itself")
	}

	// A file that we do not understand stays as it is.
	os.WriteFile(h.file, []byte("{broken"), 0o600)
	if do("POST") != http.StatusInternalServerError || read() != "{broken" {
		t.Errorf("unreadable file: %s", read())
	}
	if l, _ := filepath.Glob(filepath.Join(base, "*.tmp")); len(l) > 0 {
		t.Error("temporary file is left behind: ", l)
	}

	// A link, for example to a folder with dotfiles, stays a link.
	real := filepath.Join(base, "real.json")
	os.WriteFile(real, []byte(otherSettings), 0o600)
	os.Remove(h.file)
	if err := os.Symlink(real, h.file); err != nil {
		t.Skip("no rights to make a link: ", err)
	}
	if do("POST") != http.StatusNoContent {
		t.Fatal("turning it on through a link fails")
	}
	if st, err := os.Lstat(h.file); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), askCommand) {
		t.Error("the real file was not changed")
	}
}

func TestClaudeHookWithoutClaude(t *testing.T) {
	a, _, _ := localApp(t)
	if c := ask(newServer(a.settingsRoutes()).Handler, "POST", "localhost:8790", "/api/claude/hook", "1").Code; c != http.StatusInternalServerError {
		t.Error(c)
	}
	if err := a.hook.repair(); err != nil {
		t.Error(err)
	}
}
