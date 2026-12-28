package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClaude(t *testing.T) {
	// Een vaste tijd overdag, zodat de test ook rond middernacht draait.
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.Local)
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now, now); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	ts := func(d time.Duration) string { return now.Add(-d).UTC().Format(time.RFC3339Nano) }
	p := filepath.Join(root, "proj")
	sub := filepath.Join(p, "s1", "subagents")
	os.MkdirAll(sub, 0o755)
	asst := func(id, stop, extra, content string, in, out, cr int, d time.Duration) string {
		return fmt.Sprintf(`{"type":"assistant","sessionId":"s1","timestamp":"%s","cwd":"I:\\code\\webshop"%s,"message":{"id":"%s","model":"claude-opus-5-5-20260101","stop_reason":%s,"content":%s,"usage":{"input_tokens":%d,"output_tokens":%d,"cache_read_input_tokens":%d}}}`+"\n", ts(d), extra, id, stop, content, in, out, cr)
	}
	main := `{"type":"user","sessionId":"s1","timestamp":"` + ts(2*time.Minute) + `","cwd":"I:\\code\\webshop","message":{"content":"geheim"}}` + "\n" +
		`{"type":"ai-title","aiTitle":"Login herstellen"}` + "\n" +
		asst("m1", `"tool_use"`, "", `[{"type":"thinking"}]`, 100, 5, 9000, time.Minute) +
		asst("m1", `"tool_use"`, "", `[{"type":"tool_use","id":"t1","name":"Skill","input":{"skill":"checkticket"}}]`, 100, 50, 9000, time.Minute) +
		asst("m2", `"tool_use"`, `,"attributionSkill":"checkticket"`, `[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"echo $GEHEIM","description":"Run tests"}}]`, 200, 50, 0, time.Minute)
	write(filepath.Join(p, "s1.jsonl"), main+`{"type":"assis`)
	agent := asst("a1", `"tool_use"`, `,"isSidechain":true,"attributionAgent":"reviewer"`, `[{"type":"tool_use","id":"t3","name":"Read","input":{"file_path":"I:\\code\\auth.go"}}]`, 1000, 0, 0, 30*time.Second)
	write(filepath.Join(sub, "agent-a1.jsonl"), agent)
	write(filepath.Join(sub, "agent-a1.meta.json"), `{"agentType":"reviewer","description":"Check auth"}`)

	setLang("nl")
	c := newClaude(root)
	c.refresh(now)
	ms := c.summarize(now)
	if v := *find(ms, "claude.today").Value; v != 1400 { // m1 telt een keer, met de laatste stand
		t.Fatal("tokens", v)
	}
	if v := *find(ms, "claude.cache").Value; v != 9000 {
		t.Fatal("cache", v)
	}
	live := find(ms, "claude.live").Rows
	if len(live) != 2 || live[0].Name != "Login herstellen" || live[0].Sub != "webshop · Run tests" || live[0].State != "work" ||
		live[1].Name != "reviewer" || live[1].Sub != "Check auth · Leest auth.go" || !live[1].Child {
		t.Fatalf("%+v", live)
	}
	if s := find(ms, "claude.skills").Rows; len(s) != 1 || s[0].Value != "1×" || s[0].Sub != "250 tokens" {
		t.Fatalf("%+v", s)
	}
	if a := find(ms, "claude.agents").Rows; len(a) != 2 || a[0].Name != "reviewer" || a[0].Sub != "Opus 5.5 · 1×" {
		t.Fatalf("%+v", a)
	}

	// Aanvullen: de agent is klaar, en de halve regel wordt alsnog afgemaakt.
	write(filepath.Join(sub, "agent-a1.jsonl"), agent+asst("a2", `"end_turn"`, `,"isSidechain":true`, `[{"type":"text"}]`, 10, 0, 0, time.Second))
	write(filepath.Join(p, "s1.jsonl"), main+asst("m3", `"end_turn"`, "", `[{"type":"text"}]`, 1, 1, 0, 0))
	c.refresh(now)
	setLang("en")
	defer setLang("nl")
	live = find(c.summarize(now), "claude.live").Rows
	if live[0].State != "wait" || live[0].Sub != "webshop · Waiting for you" || live[1].State != "done" || live[1].Sub != "Check auth · Done" {
		t.Fatalf("%+v", live)
	}
}

func TestModelName(t *testing.T) {
	for in, want := range map[string]string{"claude-opus-5-5": "Opus 5.5", "claude-3-5-sonnet-20241022": "Sonnet 3.5", "claude-haiku-5-5[1m]": "Haiku 5.5"} {
		if got := modelName(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
