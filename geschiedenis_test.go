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
		t.Error("een onbekende metric heeft geen grafiek")
	}
	// Een minuut met 10, 20 en 60; daarna twee minuten niets; dan 5.
	for i, v := range []float64{10, 20, 60} {
		h.add(t0.Add(time.Duration(i)*15*time.Second), one("a", v))
	}
	h.add(t0.Add(30*time.Second), []Metric{{ID: "a"}, {ID: "tekst", Text: "x"}}) // zonder waarde telt niet mee
	h.add(t0.Add(3*time.Minute), one("a", 5))
	g := h.graph(t0.Add(3*time.Minute+30*time.Second), "a", 60)
	if len(g.Points) != 60 || g.Low != 5 || g.High != 60 || *g.Points[59] != 5 || g.Points[58] != nil || g.Points[57] != nil || *g.Points[56] != 30 || g.Points[55] != nil {
		b, _ := json.Marshal(g)
		t.Errorf("uur: %s", b)
	}
	if h.series["tekst"] != nil {
		t.Error("een metric zonder getal wordt bewaard")
	}
	// Een dag: tien minuten per punt, vast op de klok. 12:00 en 12:03 vallen samen.
	g = h.graph(t0.Add(3*time.Minute), "a", dayMinutes)
	if len(g.Points) != 144 || *g.Points[143] != 17.5 || g.Points[142] != nil || g.High != 60 {
		b, _ := json.Marshal(g)
		t.Errorf("dag: %s", b)
	}
	if g = h.graph(t0.Add(10*time.Minute), "a", dayMinutes); g.Points[143] != nil || *g.Points[142] != 17.5 {
		t.Error("na tien minuten hoort er een punt bij te komen")
	}
	// Na een uur is het uur leeg, de dag nog niet. Na een dag is alles weg.
	if h.graph(t0.Add(70*time.Minute), "a", 60) != nil || h.graph(t0.Add(70*time.Minute), "a", dayMinutes) == nil {
		t.Error("na 70 minuten")
	}
	if h.graph(t0.Add(25*time.Hour), "a", dayMinutes) != nil || len(h.series) != 0 {
		t.Error("na een dag blijft er iets staan")
	}
}

// Een etmaal lang meten: elk punt klopt, ook nadat de plekken zijn hergebruikt.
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
			t.Fatalf("uur, punt %d: %v", i, p)
		}
	}
	g = h.graph(now, "a", dayMinutes)
	for i, p := range g.Points {
		if p == nil || i > 0 && *p <= *g.Points[i-1] {
			t.Fatalf("dag, punt %d: %v", i, p)
		}
	}
	if g.High != total-1 || g.Low < total-1-dayMinutes {
		t.Errorf("uitersten: %v %v", g.Low, g.High)
	}
	// Een klok die iets achteruit gaat mag niets wissen, en hij mag niet vastlopen als de klok ver terugspringt.
	h.add(now.Add(-2*time.Minute), one("a", 1))
	if h.graph(now, "a", 60).Points[0] == nil {
		t.Error("een kleine sprong terug wist de geschiedenis")
	}
	h.add(now.Add(-48*time.Hour), one("a", 1))
	if g := h.graph(now.Add(-48*time.Hour), "a", 60); g == nil || *g.Points[59] != 1 || g.Points[58] != nil {
		t.Error("na een grote sprong terug hoort hij opnieuw te beginnen")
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
		gpu, cpu       bool // meet hij hiervoor door?
	}{{"true", "0", 0, false, false}, {"true", "60", 1, true, false}, {"true", "1440", 1, true, false}, {"false", "1440", 1, false, false}} {
		if c := put(x.enabled, x.graph); c != http.StatusNoContent {
			t.Fatal(x, c)
		}
		if n := graphs(); n != x.shown {
			t.Errorf("%v: %d grafieken", x, n)
		}
		if a.cfg.graphs("gpu") != x.gpu || a.cfg.graphs("") != x.gpu || a.cfg.graphs("cpu") != x.cpu || a.cfg.graphs("claude.") {
			t.Errorf("%v: meet voor het verkeerde door", x)
		}
	}
	if !strings.Contains(ask(h, "GET", "localhost:8790", "/api/state", "").Body.String(), `"graph":1440`) {
		t.Error("het instellingenscherm ziet de keuze niet")
	}
}

// Zonder scherm slaat de meting over wat een programma start of veel leest.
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
		t.Error("met een scherm hoort alles gemeten te worden")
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
		t.Error("meet meer dan nodig")
	}
	if !has(only("claude.today"), "claude.today") || !has(only("cpu.load"), "ram.used") {
		t.Error("meet te weinig")
	}
}
