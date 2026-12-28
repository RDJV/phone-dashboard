package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// LibreHardwareMonitor levert op Windows wat zonder adminrechten niet te lezen is,
// zoals CPU-temperatuur en ventilatoren. We lezen zijn ingebouwde webserver uit.
const lhmURL = "http://localhost:8085/data.json"

type lhmNode struct {
	Text, Value, SensorId string
	Children              []lhmNode
}

type lhmClient struct {
	mu     sync.Mutex
	busy   bool
	next   time.Time
	ms     []Metric
	cpu    *Metric
	active bool
}

// metrics geeft de laatste stand en ververst op de achtergrond, zodat een
// ontbrekende LibreHardwareMonitor de rest niet vertraagt.
func (c *lhmClient) metrics() ([]Metric, *Metric) {
	if !useLHM {
		return nil, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.busy && time.Now().After(c.next) {
		c.busy = true
		go c.refresh()
	}
	return c.ms, c.cpu
}

func (c *lhmClient) refresh() {
	var root lhmNode
	hc := http.Client{Timeout: 3 * time.Second}
	r, err := hc.Get(lhmURL)
	if err == nil {
		if r.StatusCode == 200 {
			err = json.NewDecoder(r.Body).Decode(&root)
		} else {
			err = http.ErrNotSupported
		}
		r.Body.Close()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.busy = false
	if err != nil {
		c.ms, c.cpu, c.active = nil, nil, false
		c.next = time.Now().Add(15 * time.Second)
		return
	}
	c.ms, c.cpu = parseLHM(root)
	c.active = true
	c.next = time.Now().Add(time.Second)
}

func (c *lhmClient) ok() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.active }

var lhmValue = regexp.MustCompile(`^\s*(-?\d+(?:[.,]\d+)?)\s*(°C|RPM|W)\s*$`)

func parseLHM(root lhmNode) (ms []Metric, cpu *Metric) {
	var walk func(n lhmNode, path []string)
	walk = func(n lhmNode, path []string) {
		if m := lhmValue.FindStringSubmatch(n.Value); m != nil && len(path) >= 2 {
			v, _ := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
			hw := path[len(path)-2] // ouder is de soort ("Temperatures"), daarboven de hardware
			id := n.SensorId
			if id == "" {
				id = strings.Join(append(path[1:], n.Text), "/")
			}
			x := Metric{ID: "lhm." + id, Group: tr("Sensoren: ", "Sensors: ") + hw, Label: n.Text, Unit: m[2], Value: num(v)}
			if m[2] == "°C" {
				x = tempMetric(x.ID, x.Group, x.Label, v)
				if strings.Contains(n.Text, "Tctl") || n.Text == "CPU Package" {
					t := tempMetric("cpu.temp", "CPU", tr("CPU temperatuur", "CPU temperature"), v)
					cpu = &t
				}
			}
			ms = append(ms, x)
		}
		p := append(append([]string{}, path...), n.Text)
		for _, c := range n.Children {
			walk(c, p)
		}
	}
	walk(root, nil)
	return
}
