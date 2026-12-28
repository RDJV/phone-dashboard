package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func one(id string, v float64) []Metric { return []Metric{{ID: id, Value: num(v)}} }

func TestHistory(t *testing.T) {
	var h history
	t0 := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	if h.graph(t0, "a", 60) != nil {
		t.Error("an unknown metric has no chart")
	}
	// A minute with 10, 20 and 60; then two minutes of nothing; then 5.
	for i, v := range []float64{10, 20, 60} {
		h.add(t0.Add(time.Duration(i)*15*time.Second), one("a", v))
	}
	h.add(t0.Add(30*time.Second), []Metric{{ID: "a"}, {ID: "text", Text: "x"}}) // without a value it does not count
	h.add(t0.Add(3*time.Minute), one("a", 5))
	g := h.graph(t0.Add(3*time.Minute+30*time.Second), "a", 60)
	if len(g.Points) != 60 || g.Low != 5 || g.High != 60 || *g.Points[59] != 5 || g.Points[58] != nil || g.Points[57] != nil || *g.Points[56] != 30 || g.Points[55] != nil {
		b, _ := json.Marshal(g)
		t.Errorf("hour: %s", b)
	}
	if h.series["text"] != nil {
		t.Error("a metric without a number is stored")
	}
	// A day: ten minutes per point, fixed to the clock. 12:00 and 12:03 fall together.
	g = h.graph(t0.Add(3*time.Minute), "a", dayMinutes)
	if len(g.Points) != 144 || *g.Points[143] != 17.5 || g.Points[142] != nil || g.High != 60 {
		b, _ := json.Marshal(g)
		t.Errorf("day: %s", b)
	}
	if g = h.graph(t0.Add(10*time.Minute), "a", dayMinutes); g.Points[143] != nil || *g.Points[142] != 17.5 {
		t.Error("after ten minutes there should be one more point")
	}
	// After an hour the hour is empty, the day is not yet. After a day everything is gone.
	if h.graph(t0.Add(70*time.Minute), "a", 60) != nil || h.graph(t0.Add(70*time.Minute), "a", dayMinutes) == nil {
		t.Error("after 70 minutes")
	}
	if h.graph(t0.Add(25*time.Hour), "a", dayMinutes) != nil || len(h.series) != 0 {
		t.Error("something is left after a day")
	}
}

// Measure for a full day: every point is right, also after the slots have been reused.
func TestHistoryFullDay(t *testing.T) {
	var h history
	t0 := time.Date(2026, 3, 10, 7, 3, 0, 0, time.UTC)
	const total = 3000
	for i := range total {
		h.add(t0.Add(time.Duration(i)*time.Minute), one("a", float64(i)))
	}
	now := t0.Add((total - 1) * time.Minute)
	g := h.graph(now, "a", 60)
	for i, p := range g.Points {
		if p == nil || *p != float64(total-60+i) {
			t.Fatalf("hour, point %d: %v", i, p)
		}
	}
	g = h.graph(now, "a", dayMinutes)
	for i, p := range g.Points {
		if p == nil || i > 0 && *p <= *g.Points[i-1] {
			t.Fatalf("day, point %d: %v", i, p)
		}
	}
	if g.High != total-1 || g.Low < total-1-dayMinutes {
		t.Errorf("extremes: %v %v", g.Low, g.High)
	}
	// A clock that goes back a little must not erase anything, and it must not hang when the clock jumps far back.
	h.add(now.Add(-2*time.Minute), one("a", 1))
	if h.graph(now, "a", 60).Points[0] == nil {
		t.Error("a small jump back erases the history")
	}
	h.add(now.Add(-48*time.Hour), one("a", 1))
	if g := h.graph(now.Add(-48*time.Hour), "a", 60); g == nil || *g.Points[59] != 1 || g.Points[58] != nil {
		t.Error("after a big jump back it should start again")
	}
}

func TestGraphSetting(t *testing.T) {
	a, _, _ := localApp(t)
	h, phone := newServer(a.settingsRoutes()).Handler, newServer(a.displayRoutes()).Handler
	put := func(enabled, graph string) int {
		r := httptest.NewRequest("PUT", "http://localhost:8790/api/device/abc", strings.NewReader(`{"name":"T","enabled":`+enabled+`,"graph":`+graph+`,
			"items":[{"id":"gpu0.temp","big":true},{"id":"cpu.load","big":false},{"id":"claude.live","kind":"list","big":true}]}`))
		r.Header.Set("X-Dashboard", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, bad := range []string{"-1", "5", "100000000"} {
		if c := put("true", bad); c != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, c)
		}
	}
	a.sampler.history.add(time.Now(), []Metric{{ID: "gpu0.temp", Value: num(61)}, {ID: "cpu.load", Value: num(7)}})
	graphs := func() int {
		return strings.Count(ask(phone, "GET", "localhost:8765", "/stats/abc", "").Body.String(), `"g":{`)
	}
	for _, x := range []struct {
		enabled, graph string
		shown          int
		gpu, cpu       bool // does it keep measuring for this?
	}{{"true", "0", 0, false, false}, {"true", "60", 1, true, false}, {"true", "1440", 1, true, false}, {"false", "1440", 1, false, false}} {
		if c := put(x.enabled, x.graph); c != http.StatusNoContent {
			t.Fatal(x, c)
		}
		if n := graphs(); n != x.shown {
			t.Errorf("%v: %d charts", x, n)
		}
		if a.cfg.graphs("gpu") != x.gpu || a.cfg.graphs("") != x.gpu || a.cfg.graphs("cpu") != x.cpu || a.cfg.graphs("claude.") {
			t.Errorf("%v: keeps measuring for the wrong thing", x)
		}
	}
	if !strings.Contains(ask(h, "GET", "localhost:8790", "/api/state", "").Body.String(), `"graph":1440`) {
		t.Error("the settings page does not see the choice")
	}
}

// Without a screen the measurement skips what starts a program or reads a lot.
func TestBackgroundMeasuresLess(t *testing.T) {
	s := &Sampler{claude: newClaude(t.TempDir())}
	s.claude.found, s.claude.ready = true, true
	has := func(want func(string) bool, prefix string) bool {
		for _, m := range s.collect(t.Context(), want) {
			if strings.HasPrefix(m.ID, prefix) {
				return true
			}
		}
		return false
	}
	if !has(everything, "claude.today") || !has(everything, "claude.limit") {
		t.Error("with a screen everything should be measured")
	}
	only := func(ids ...string) func(string) bool {
		return func(p string) bool {
			for _, id := range ids {
				if strings.HasPrefix(id, p) {
					return true
				}
			}
			return false
		}
	}
	if has(only("cpu.load"), "claude.") || has(only("cpu.load"), "gpu") || has(only("claude.today"), "claude.limit") {
		t.Error("measures more than needed")
	}
	if !has(only("claude.today"), "claude.today") || !has(only("cpu.load"), "ram.used") {
		t.Error("measures too little")
	}
}
