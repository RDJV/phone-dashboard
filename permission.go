package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The session files do not tell that Claude Code is waiting for permission. Claude Code can start a
// program when it does: a hook. If the user turns this on, we add a hook to the settings of Claude Code
// that starts this program with "claude-asks". It only records which session asked and when, in a folder
// of its own next to the session files. We never store the command itself.
//
// A hook of the Notification kind cannot approve or block anything.

const (
	askCommand = "claude-asks"
	askEvent   = "Notification"
	askType    = "permission_prompt"
)

// askDirOf is not with the settings of the app on purpose: Windows gives programs from the Store, which
// the Claude app can be, their own copy of AppData.
func askDirOf(root string) string {
	if root == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(root), programName)
}

// saveAsk is what the hook does. The input comes from Claude Code.
func saveAsk(in io.Reader, dir string, now time.Time) error {
	var v struct {
		Session string `json:"session_id"`
		Type    string `json:"notification_type"`
	}
	if err := json.NewDecoder(io.LimitReader(in, 1<<20)).Decode(&v); err != nil {
		return err
	}
	if v.Type != askType {
		return nil
	}
	if !reSession.MatchString(v.Session) { // becomes a file name
		return errors.New("unknown form of session id")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, v.Session), []byte(now.UTC().Format(time.RFC3339Nano)), 0o600)
}

// readAsks reads what the hook recorded and removes what is too old.
func readAsks(dir string, now time.Time) map[string]time.Time {
	out := map[string]time.Time{}
	if dir == "" {
		return out
	}
	entries, _ := os.ReadDir(dir) // only exists after the first question
	for _, e := range entries {
		if e.IsDir() || !reSession.MatchString(e.Name()) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, string(b))
		if err != nil { // the hook may still be writing
			continue
		}
		if now.Sub(at) >= waitWindow {
			os.Remove(p)
			continue
		}
		out[e.Name()] = at
	}
	return out
}

// claudeHook puts the hook into the settings of Claude Code and takes it out again.
type claudeHook struct {
	mu   sync.Mutex
	file string // Claude Code's settings.json, or empty if there is none
	dir  string // see askDirOf
	self string // this program
}

func newClaudeHook(root string) *claudeHook {
	self, err := os.Executable()
	if root == "" || err != nil {
		return &claudeHook{}
	}
	return &claudeHook{file: filepath.Join(filepath.Dir(root), "settings.json"), dir: askDirOf(root), self: self}
}

type hookEntry struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"` // with args Claude Code starts the program itself, without a shell
	Async   bool     `json:"async"`
	Timeout int      `json:"timeout"`
}

// on reports whether our hook is on, and with which program.
func (h *claudeHook) on() (command string, ok bool) {
	if h.file == "" {
		return "", false
	}
	b, err := os.ReadFile(h.file)
	if err != nil {
		return "", false
	}
	var s struct {
		Hooks map[string]json.RawMessage `json:"hooks"`
	}
	var groups []struct {
		Hooks []json.RawMessage `json:"hooks"`
	}
	if json.Unmarshal(b, &s) != nil || json.Unmarshal(s.Hooks[askEvent], &groups) != nil {
		return "", false
	}
	for _, g := range groups {
		for _, raw := range g.Hooks {
			if c, ours := ourHook(raw); ours {
				return c, true
			}
		}
	}
	return "", false
}

func ourHook(raw json.RawMessage) (command string, ok bool) {
	var e struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
	if json.Unmarshal(raw, &e) != nil || len(e.Args) == 0 || e.Args[0] != askCommand {
		return "", false
	}
	return e.Command, true
}

// repair fixes the path if the program was moved. If the old path still exists, it is left alone.
func (h *claudeHook) repair() error {
	c, ok := h.on()
	if !ok || c == h.self {
		return nil
	}
	if _, err := os.Stat(c); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return h.set(true)
}

func (h *claudeHook) set(on bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.file == "" {
		return errors.New("no Claude Code")
	}
	path := h.file
	if p, err := filepath.EvalSymlinks(path); err == nil { // a link must stay a link
		path = p
	}
	mode := fs.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	old, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		old, err = []byte("{}\n"), nil
	}
	if err != nil {
		return err
	}
	var add *hookEntry
	if on {
		add = &hookEntry{"command", h.self, []string{askCommand, h.dir}, true, 10}
	}
	b, err := withHook(old, add)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if !bytes.Equal(b, old) {
		tmp := path + "." + programName + ".tmp"
		if err := os.WriteFile(tmp, b, mode); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if !on {
		os.RemoveAll(h.dir)
	}
	return nil
}

// withHook returns the settings with our hook, or without it if add is nil. Everything else stays, in the
// same order. If the hook was not there and is not needed, nothing changes.
func withHook(settings []byte, add *hookEntry) ([]byte, error) {
	top, err := parseObject(settings)
	if err != nil {
		return nil, err
	}
	hooks, err := parseObject(top.get("hooks"))
	if err != nil {
		return nil, fmt.Errorf("hooks: %w", err)
	}
	var groups, keep []json.RawMessage
	if raw := hooks.get(askEvent); raw != nil {
		if err := json.Unmarshal(raw, &groups); err != nil {
			return nil, fmt.Errorf("%s: %w", askEvent, err)
		}
	}
	found := false
	for _, raw := range groups {
		g, err := parseObject(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", askEvent, err)
		}
		var entries, rest []json.RawMessage
		if json.Unmarshal(g.get("hooks"), &entries) != nil {
			keep = append(keep, raw)
			continue
		}
		for _, e := range entries {
			if _, ours := ourHook(e); !ours {
				rest = append(rest, e)
			}
		}
		if len(rest) == len(entries) {
			keep = append(keep, raw)
			continue
		}
		found = true
		if len(rest) > 0 {
			keep = append(keep, g.with("hooks", encode(rest)).encode())
		}
	}
	if add == nil && !found {
		return settings, nil
	}
	if add != nil {
		keep = append(keep, jsonObject{{"matcher", encode(askType)}, {"hooks", encode([]*hookEntry{add})}}.encode())
	}
	if len(keep) > 0 {
		hooks = hooks.with(askEvent, encode(keep))
	} else {
		hooks = hooks.without(askEvent)
	}
	if len(hooks) > 0 {
		top = top.with("hooks", hooks.encode())
	} else {
		top = top.without("hooks")
	}
	var out bytes.Buffer
	if err := json.Indent(&out, top.encode(), "", "  "); err != nil {
		return nil, err
	}
	if bytes.HasSuffix(settings, []byte("\n")) {
		out.WriteByte('\n')
	}
	return out.Bytes(), nil
}

// jsonObject keeps the order of the fields; a map would shuffle someone else's file.
type jsonObject []jsonField

type jsonField struct {
	key string
	val json.RawMessage
}

func parseObject(b []byte) (jsonObject, error) {
	if len(b) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if t, err := d.Token(); err != nil {
		return nil, err
	} else if t != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var o jsonObject
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, err
		}
		f := jsonField{key: k.(string)}
		if err := d.Decode(&f.val); err != nil {
			return nil, err
		}
		o = append(o, f)
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("text after the end")
	}
	return o, nil
}

func (o jsonObject) get(key string) json.RawMessage {
	for _, f := range o {
		if f.key == key {
			return f.val
		}
	}
	return nil
}

func (o jsonObject) with(key string, val json.RawMessage) jsonObject {
	out := append(jsonObject{}, o...)
	for i := range out {
		if out[i].key == key {
			out[i].val = val
			return out
		}
	}
	return append(out, jsonField{key, val})
}

func (o jsonObject) without(key string) (out jsonObject) {
	for _, f := range o {
		if f.key != key {
			out = append(out, f)
		}
	}
	return
}

func (o jsonObject) encode() json.RawMessage {
	var fields []string
	for _, f := range o {
		fields = append(fields, string(encode(f.key))+":"+string(f.val))
	}
	return json.RawMessage("{" + strings.Join(fields, ",") + "}")
}

// encode leaves characters such as & and < alone.
func encode(v any) json.RawMessage {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err) // only our own types
	}
	return bytes.TrimSpace(b.Bytes())
}
