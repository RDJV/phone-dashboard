package main

import (
	"math"
	"slices"
	"strings"
	"sync"
	"time"
)

// For charts of an hour or a day the app keeps every minute of each metric for one day. That is only
// in memory, about 17 kB per metric, so it starts again when the app restarts.

const (
	dayMinutes      = 24 * 60
	backgroundEvery = 10 * time.Second // how often to measure when no screen is watching
)

// graphSpans are the choices per device, in minutes. With 0 the screen itself keeps the last few minutes.
var graphSpans = []int{0, 60, dayMinutes}

type history struct {
	mu     sync.Mutex
	at     int64 // last minute, counted from 1970
	series map[string]*series
}

// series has a slot for every minute of the day, which is reused after a day. NaN = not measured.
type series struct {
	avg, low, high [dayMinutes]float32
	sum            float64 // of the minute that is running now
	n              int
	last           int64
}

func (s *series) clear(minute int64) {
	i, nan := minute%dayMinutes, float32(math.NaN())
	s.avg[i], s.low[i], s.high[i], s.sum, s.n = nan, nan, nan, 0, 0
}

// advance empties the minutes that have passed since the last time.
func (h *history) advance(now time.Time) {
	minute := now.Unix() / 60
	if h.series == nil || minute < h.at-10 { // the clock was set back a lot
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

// Graph is a chart over a longer time. Points without a measurement are nil.
type Graph struct {
	Minutes int        `json:"m"`
	Points  []*float64 `json:"p"`
	Low     float64    `json:"lo"` // the real extremes; the points are averages
	High    float64    `json:"hi"`
}

// graph returns an hour in points of one minute, or a day in points of ten minutes. The points are
// fixed to the clock, so that the chart does not change shape with every measurement.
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
	if g.Low > g.High { // nothing measured in this time
		return nil
	}
	return g
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// graphs reports whether an enabled device has a long chart of a metric that starts like this. Only
// for those the app keeps measuring when no screen is watching.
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
