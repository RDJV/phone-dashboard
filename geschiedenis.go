package main

import (
	"math"
	"slices"
	"strings"
	"sync"
	"time"
)

// Voor grafieken over een uur of een dag bewaart de app per metric een dag lang elke minuut. Dat staat
// alleen in het geheugen, zo'n 17 kB per metric, en begint dus opnieuw als de app opnieuw start.

const (
	dayMinutes      = 24 * 60
	backgroundEvery = 10 * time.Second // zo vaak meten als er geen scherm kijkt
)

// graphSpans zijn de keuzes per toestel, in minuten. Bij 0 houdt het scherm zelf de laatste minuten bij.
var graphSpans = []int{0, 60, dayMinutes}

type history struct {
	mu     sync.Mutex
	at     int64 // laatste minuut, geteld vanaf 1970
	series map[string]*series
}

// series heeft een plek per minuut van de dag, die na een dag wordt hergebruikt. NaN = niet gemeten.
type series struct {
	avg, low, high [dayMinutes]float32
	sum            float64 // van de minuut die nu loopt
	n              int
	last           int64
}

func (s *series) clear(minute int64) {
	i, nan := minute%dayMinutes, float32(math.NaN())
	s.avg[i], s.low[i], s.high[i], s.sum, s.n = nan, nan, nan, 0, 0
}

// advance maakt de minuten leeg die sinds de vorige keer voorbij zijn gegaan.
func (h *history) advance(now time.Time) {
	minute := now.Unix() / 60
	if h.series == nil || minute < h.at-10 { // de klok is flink teruggezet
		h.series, h.at = map[string]*series{}, minute
	}
	for id, s := range h.series {
		if minute-s.last >= dayMinutes {
			delete(h.series, id)
			continue
		}
		for m := h.at + 1; m <= minute; m++ {
			s.clear(m)
		}
	}
	h.at = max(h.at, minute)
}

func (h *history) add(now time.Time, ms []Metric) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.advance(now)
	i := h.at % dayMinutes
	for _, m := range ms {
		if m.Value == nil {
			continue
		}
		s := h.series[m.ID]
		if s == nil {
			s = &series{}
			for k := range int64(dayMinutes) {
				s.clear(k)
			}
			h.series[m.ID] = s
		}
		v := float32(*m.Value)
		if s.n == 0 {
			s.low[i], s.high[i] = v, v
		}
		s.low[i], s.high[i] = min(s.low[i], v), max(s.high[i], v)
		s.sum, s.n, s.last = s.sum+*m.Value, s.n+1, h.at
		s.avg[i] = float32(s.sum / float64(s.n))
	}
}

// Graph is een grafiek over een langere tijd. Punten zonder meting zijn nil.
type Graph struct {
	Minutes int        `json:"m"`
	Points  []*float64 `json:"p"`
	Low     float64    `json:"lo"` // echte uitersten; de punten zijn gemiddelden
	High    float64    `json:"hi"`
}

// graph geeft een uur in punten van een minuut, of een dag in punten van tien minuten. De punten liggen
// vast op de klok, zodat de grafiek niet bij elke meting van vorm verandert.
func (h *history) graph(now time.Time, id string, minutes int) *Graph {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.advance(now)
	s := h.series[id]
	if s == nil {
		return nil
	}
	step := int64(1)
	if minutes > 60 {
		step = 10
	}
	count := int64(minutes) / step
	g := &Graph{Minutes: minutes, Points: make([]*float64, count), Low: math.Inf(1), High: math.Inf(-1)}
	first := h.at/step - count + 1
	for p := range count {
		sum, n := 0.0, 0
		for m := (first + p) * step; m < (first+p+1)*step && m <= h.at; m++ {
			i := m % dayMinutes
			if v := float64(s.avg[i]); !math.IsNaN(v) {
				sum, n = sum+v, n+1
				g.Low, g.High = min(g.Low, round2(float64(s.low[i]))), max(g.High, round2(float64(s.high[i])))
			}
		}
		if n > 0 {
			g.Points[p] = num(round2(sum / float64(n)))
		}
	}
	if g.Low > g.High { // in deze tijd niets gemeten
		return nil
	}
	return g
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// graphs meldt of een toestel dat aanstaat een lange grafiek heeft van een metric die zo begint. Alleen
// daarvoor meet de app door als er geen scherm kijkt.
func (c *Config) graphs(prefix string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, d := range c.Devices {
		if d.Enabled && d.Graph > 0 && slices.ContainsFunc(d.Items, func(it Item) bool { return it.Big && it.Kind != "list" && strings.HasPrefix(it.ID, prefix) }) {
			return true
		}
	}
	return false
}
