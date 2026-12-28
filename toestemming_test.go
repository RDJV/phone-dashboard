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

// Wie jou nodig heeft staat bovenaan, en alleen zolang dat zo is.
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
	setLang("en")
	defer setLang("nl")
	for name, x := range map[string]struct {
		files []*ccFile
		asked map[string]time.Time
		want  string // per sessie: titel, toestand en wat hij doet
	}{
		"vraag boven werk, klaar onderaan": {[]*ccFile{file(s1, "Edit", false, time.Second), file(s2, "AskUserQuestion", false, 5*time.Minute), file(s3, "text", true, time.Second)}, nil,
			"2 ask Has a question for you, 1 work Editing, 3 wait Waiting for you"},
		"langst wachtende vraag eerst": {[]*ccFile{file(s1, "AskUserQuestion", false, time.Minute), file(s2, "ExitPlanMode", false, 5*time.Minute)}, nil,
			"2 ask Has a question for you, 1 ask Has a question for you"},
		"afgebroken vraag is geen vraag": {[]*ccFile{file(s1, "AskUserQuestion", true, time.Minute)}, nil, "1 wait Waiting for you"},
		"vraagt toestemming":             {[]*ccFile{file(s1, "Bash", false, 66*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 ask Asks for permission"},
		"blijft staan na tien minuten":   {[]*ccFile{file(s1, "Bash", false, 20*time.Minute)}, map[string]time.Time{s1: ago(19 * time.Minute)}, "1 ask Asks for permission"},
		"antwoord gegeven":               {[]*ccFile{file(s1, "Bash", false, 10*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 work Running a command"},
		"subagent vraagt het":            {[]*ccFile{file(s1, "Agent", false, 5*time.Minute), agent(s1, "Bash", 66*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 ask Asks for permission"},
		"subagent kreeg antwoord":        {[]*ccFile{file(s1, "Agent", false, 90*time.Second), agent(s1, "Bash", 10*time.Second)}, map[string]time.Time{s1: ago(time.Minute)}, "1 work Delegating to"},
		"oude afgebroken subagent":       {[]*ccFile{file(s1, "Edit", false, time.Second), agent(s1, "Bash", time.Hour)}, map[string]time.Time{s1: ago(time.Minute)}, "1 work Editing"},
		"melding van een andere sessie":  {[]*ccFile{file(s1, "Bash", false, 66*time.Second)}, map[string]time.Time{s2: ago(time.Minute)}, "1 work Running a command"},
		"melding is te oud":              {[]*ccFile{file(s1, "Bash", false, 41*time.Minute)}, map[string]time.Time{s1: ago(40 * time.Minute)}, ""},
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
				t.Errorf("%s: tijd van de vraag is %d bij %s", name, r.Asked, r.State)
			}
		}
		if s := strings.Join(got, ", "); s != x.want {
			t.Errorf("%s:\n kreeg    %s\n verwacht %s", name, s, x.want)
		}
		if n != working {
			t.Errorf("%s: %d sessies bezig, verwacht %d", name, working, n)
		}
	}
}

func TestSaveAsk(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	dir := filepath.Join(t.TempDir(), "app")
	in := func(session, kind string) *strings.Reader {
		b, _ := json.Marshal(map[string]string{"session_id": session, "notification_type": kind, "message": "GEHEIM", "cwd": "GEHEIM"})
		return strings.NewReader(string(b))
	}
	if err := saveAsk(in(s1, askType), dir, now); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, s1))
	if strings.Contains(string(b), "GEHEIM") {
		t.Error("er is meer bewaard dan de tijd: ", string(b))
	}
	if err := saveAsk(in(s2, "idle_prompt"), dir, now); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", "..", "../" + s3, s3 + "/x", `..\` + s3} {
		if saveAsk(in(bad, askType), dir, now) == nil {
			t.Errorf("sessie-id %q is aangenomen", bad)
		}
	}
	if saveAsk(strings.NewReader("geen json"), dir, now) == nil {
		t.Error("onleesbare invoer is aangenomen")
	}
	os.WriteFile(filepath.Join(dir, s3), []byte("half"), 0o600)
	os.WriteFile(filepath.Join(dir, "iets anders"), []byte(now.Format(time.RFC3339Nano)), 0o600)
	if got := readAsks(dir, now.Add(time.Minute)); len(got) != 1 || !got[s1].Equal(now) {
		t.Errorf("gelezen: %v", got)
	}
	if got := readAsks(dir, now.Add(waitWindow)); len(got) != 0 {
		t.Errorf("te oud, toch gelezen: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, s1)); err == nil {
		t.Error("een oude melding blijft liggen")
	}
	if got := readAsks(filepath.Join(dir, "bestaat niet"), now); len(got) != 0 {
		t.Error(got)
	}
}

// De hook en de lezer samen, zoals het echt loopt.
func TestAskFromHook(t *testing.T) {
	now := time.Now()
	base := t.TempDir()
	root := filepath.Join(base, "projects")
	os.MkdirAll(filepath.Join(root, "p"), 0o755)
	line := fmt.Sprintf(`{"type":"assistant","sessionId":"%s","timestamp":"%s","cwd":"/code/webshop","message":{"id":"m","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t","name":"Bash","input":{"command":"GEHEIM"}}]}}`+"\n",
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
		t.Error("zonder melding:", s)
	}
	if err := saveAsk(strings.NewReader(`{"session_id":"`+s1+`","notification_type":"permission_prompt"}`), askDirOf(root), now); err != nil {
		t.Fatal(err)
	}
	if s := state(); s != "ask" {
		t.Error("met melding:", s)
	}
}

const otherSettings = `{
  "model": "opus",
  "env": {"B": "a && b <c>", "A": "é"},
  "hooks": {
    "Stop": [{"hooks": [{"type": "command", "command": "echo klaar"}]}],
    "Notification": [{"matcher": "", "hooks": [{"type": "command", "command": "ping"}]}]
  },
  "big": 12345678901234567890
}
`

func TestWithHook(t *testing.T) {
	entry := &hookEntry{"command", `C:\Mijn map\phone & dashboard.exe`, []string{askCommand, `C:\x`}, true, 10}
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
	// Aan en weer uit geeft dezelfde inhoud, in dezelfde volgorde.
	compact := func(s string) string { return strings.NewReplacer(" ", "", "\n", "").Replace(s) }
	for _, s := range []string{otherSettings, "{}", "{}\n", `{"hooks":{}}`, `{"b":1,"a":[{"z":null,"y":1.50}]}`} {
		want := compact(s)
		if s == `{"hooks":{}}` {
			want = "{}"
		}
		if got := indent(s); compact(got) != want || strings.HasSuffix(got, "\n") != strings.HasSuffix(s, "\n") {
			t.Errorf("aan en uit:\n%s\nwas\n%s", got, s)
		}
	}
	on, _ := withHook([]byte(otherSettings), entry)
	for _, want := range []string{`"a && b <c>"`, "12345678901234567890", `"echo klaar"`, `"ping"`, `"matcher": "permission_prompt"`, `phone & dashboard.exe`, `"async": true`} {
		if !strings.Contains(string(on), want) {
			t.Errorf("mist %s in\n%s", want, on)
		}
	}
	if again, _ := withHook(on, entry); string(again) != string(on) {
		t.Errorf("twee keer aanzetten geeft iets anders:\n%s", again)
	}
	// Staat er niets van ons in, dan blijft het bestand tot op de letter gelijk.
	if b, err := withHook([]byte(otherSettings), nil); err != nil || string(b) != otherSettings {
		t.Errorf("uitzetten zonder hook: %v\n%s", err, b)
	}
	// Een hook van iemand anders in dezelfde groep blijft staan.
	mixed := fmt.Sprintf(`{"hooks":{"Notification":[{"hooks":[{"command":"eigen"},{"command":"oud","args":["%s","x"]}]}]}}`, askCommand)
	if b, err := withHook([]byte(mixed), nil); err != nil || compact(string(b)) != `{"hooks":{"Notification":[{"hooks":[{"command":"eigen"}]}]}}` {
		t.Errorf("gedeelde groep: %v\n%s", err, b)
	}
	for _, bad := range []string{"{", "[]", `{"a":1} x`, `{"hooks":[]}`, `{"hooks":{"Notification":{}}}`, `{"hooks":{"Notification":[1]}}`, `{"a":1,}`, "// uitleg\n{}"} {
		if b, err := withHook([]byte(bad), entry); err == nil {
			t.Errorf("%s is aangenomen: %s", bad, b)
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
		t.Error("uitzetten hoort geen bestand te maken")
	}
	if do("POST") != http.StatusNoContent {
		t.Fatal("aanzetten zonder bestaand bestand mislukt")
	}
	if c, on := h.on(); !on || c != h.self {
		t.Errorf("staat niet aan: %q %v", c, on)
	}
	if !strings.Contains(ask(srv, "GET", "localhost:8790", "/api/state", "").Body.String(), `"claudeHook":true`) {
		t.Error("het instellingenscherm ziet de hook niet")
	}

	// Verplaatst programma: alleen aanpassen als het oude er niet meer is.
	self := h.self
	h.self = filepath.Join(base, "nieuw.exe")
	if err := h.repair(); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.on(); c != self {
		t.Error("het oude programma bestaat nog, dus dat hoort te blijven: ", c)
	}
	b, _ := json.Marshal(self)
	os.WriteFile(h.file, []byte(strings.Replace(read(), string(b), `"/weg/oud"`, 1)), 0o600)
	if err := h.repair(); err != nil {
		t.Fatal(err)
	}
	if c, _ := h.on(); c != h.self {
		t.Error("pad niet bijgewerkt: ", c)
	}

	os.MkdirAll(h.dir, 0o700)
	if do("DELETE") != http.StatusNoContent || strings.TrimSpace(read()) != "{}" {
		t.Errorf("uitzetten: %s", read())
	}
	if _, err := os.Stat(h.dir); err == nil {
		t.Error("de map met meldingen blijft liggen")
	}
	if err := h.repair(); err != nil || strings.TrimSpace(read()) != "{}" {
		t.Error("bijwerken zet de hook zelf aan")
	}

	// Een bestand dat we niet begrijpen blijft zoals het is.
	os.WriteFile(h.file, []byte("{kapot"), 0o600)
	if do("POST") != http.StatusInternalServerError || read() != "{kapot" {
		t.Errorf("onleesbaar bestand: %s", read())
	}
	if l, _ := filepath.Glob(filepath.Join(base, "*.tmp")); len(l) > 0 {
		t.Error("tijdelijk bestand blijft liggen: ", l)
	}

	// Een link, bijvoorbeeld naar een map met dotfiles, blijft een link.
	real := filepath.Join(base, "echt.json")
	os.WriteFile(real, []byte(otherSettings), 0o600)
	os.Remove(h.file)
	if err := os.Symlink(real, h.file); err != nil {
		t.Skip("geen rechten voor een link: ", err)
	}
	if do("POST") != http.StatusNoContent {
		t.Fatal("aanzetten via een link mislukt")
	}
	if st, err := os.Lstat(h.file); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("de link is vervangen door een bestand")
	}
	if b, _ := os.ReadFile(real); !strings.Contains(string(b), askCommand) {
		t.Error("het echte bestand is niet aangepast")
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
