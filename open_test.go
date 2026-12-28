package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestOpenSession(t *testing.T) {
	const vs, desk, term, old = "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", "33333333-3333-4333-8333-333333333333", "44444444-4444-4444-8444-444444444444"
	dir := t.TempDir()
	c := newClaude("x")
	now := time.Now()
	for id, f := range map[string]*ccFile{
		vs:       {app: appVSCode, cwd: dir, last: now},
		desk:     {app: appClaude, cwd: dir, last: now},
		term:     {last: now},
		old:      {app: appVSCode, cwd: dir, last: now.Add(-3 * time.Hour)},
		"../x&y": {app: appVSCode, cwd: dir, last: now},
	} {
		f.session = id
		c.files[id] = f
	}
	var calls []string
	var fail error
	a := &App{cfg: &Config{}, sampler: &Sampler{claude: c}, opener: &opener{
		folder: func(_ context.Context, d string) { calls = append(calls, "map "+d) },
		url:    func(u string) error { calls = append(calls, u); return fail },
	}}
	h := localOnly(a.displayRoutes())
	do := func(id, header string) int {
		r := httptest.NewRequest("POST", "http://localhost:8765/open/"+id, nil)
		if header != "" {
			r.Header.Set("X-Dashboard", header)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, x := range []struct {
		name, id, header string
		code             int
		want             []string
	}{
		{"vs code", vs, "1", 204, []string{"map " + dir, "vscode://anthropic.claude-code/open?session=" + vs}},
		{"claude-app", desk, "1", 204, []string{"claude://resume?session=" + desk}},
		{"zonder header", vs, "", 403, nil},
		{"terminal", term, "1", 404, nil},
		{"niet meer in de lijst", old, "1", 404, nil},
		{"onbekend", "55555555-5555-4555-8555-555555555555", "1", 404, nil},
		{"vreemd id", "..%2Fx&y", "1", 404, nil},
	} {
		calls, a.opener.next = nil, time.Time{}
		if got := do(x.id, x.header); got != x.code || !slices.Equal(calls, x.want) {
			t.Errorf("%s: %d %q", x.name, got, calls)
		}
	}
	calls, a.opener.next = nil, time.Time{}
	if do(vs, "1") != 204 || do(vs, "1") != http.StatusTooManyRequests || len(calls) != 2 {
		t.Errorf("twee keer tikken: %q", calls)
	}
	fail, a.opener.next = errors.New("kapot"), time.Time{}
	if do(vs, "1") != 500 {
		t.Error("een fout hoort zichtbaar te zijn")
	}
	rows, _, _ := c.live(now)
	for _, r := range rows {
		if (r.App != "") != (r.ID == vs || r.ID == desk) {
			t.Errorf("%+v", r)
		}
	}
}

func TestAppOf(t *testing.T) {
	for in, want := range map[string]string{"claude-vscode": appVSCode, "claude-desktop": appClaude, "claude-desktop-3p": appClaude, "cli": "", "sdk-cli": "", "": ""} {
		if got := appOf(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}
