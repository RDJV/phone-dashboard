package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
)

// Metric is a measured value. Value is nil if it cannot be read right now.
type Metric struct {
	ID     string   `json:"id"`
	Group  string   `json:"group"`
	Label  string   `json:"label"`
	Unit   string   `json:"unit"`
	Value  *float64 `json:"value"`
	Max    *float64 `json:"max,omitempty"`
	Text   string   `json:"text,omitempty"` // for clock and uptime
	Warn   float64  `json:"warn,omitempty"`
	Hot    float64  `json:"hot,omitempty"`
	Kind   string   `json:"kind,omitempty"` // "list" for a list with Rows
	Rows   []Row    `json:"rows,omitempty"`
	Empty  string   `json:"empty,omitempty"`  // text when the list is empty
	Note   string   `json:"note,omitempty"`   // note after the name, such as when a limit resets
	Hidden int      `json:"hidden,omitempty"` // lines left out because the user hid them
}

// Row is a line in a list.
type Row struct {
	Key   string   `json:"k,omitempty"` // for hiding the line; see hide.go
	Name  string   `json:"n"`
	Sub   string   `json:"s,omitempty"`
	Good  string   `json:"g,omitempty"` // good news, in green before Sub
	Value string   `json:"v,omitempty"`
	Share *float64 `json:"p,omitempty"`  // 0..1, draws a bar
	State string   `json:"st,omitempty"` // ask (needs you), work, wait or done; for checks also fail, ok and idle
	Child bool     `json:"c,omitempty"`  // belongs to the line above
	ID    string   `json:"id,omitempty"` // session, pull request or check that can be opened
	App   string   `json:"a,omitempty"`  // where: vscode, claude, github or gitlab
	Asked int64    `json:"t,omitempty"`  // with ask: since when, so that the screen can tell two questions apart
}

func itoa(n int) string { return strconv.Itoa(n) }

func num(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

const gib = 1 << 30

// Sampler measures while a screen or settings window is watching. For charts of an hour or a day it also
// keeps measuring afterwards, but less often and only what is in such a chart.
type Sampler struct {
	mu       sync.Mutex
	metrics  []Metric
	lastUsed time.Time
	first    chan struct{} // closed once the first measurement is done

	history history
	graphs  func(prefix string) bool // is there a long chart of such metrics? nil = no

	kick    chan struct{}
	lhm     lhmClient
	disks   []Metric
	disksIn string // language of the names in disks
	claude  *claudeReader
	usage   usageClient
	pulls   []*prClient // GitHub and GitLab; empty = not available, such as in the service on a server
	disksAt time.Time
	netAt   time.Time
	netDown uint64
	netUp   uint64
}

func newSampler() *Sampler {
	return &Sampler{kick: make(chan struct{}, 1), first: make(chan struct{}), lastUsed: time.Now(), claude: newClaude(claudeRoot())}
}

func (s *Sampler) run(ctx context.Context) {
	cpu.Percent(0, false) // the first call only sets the starting point
	started := false
	var measured time.Time
	t := time.NewTicker(1500 * time.Millisecond)
	defer t.Stop()
	for {
		s.mu.Lock()
		active := time.Since(s.lastUsed) < 20*time.Second
		s.mu.Unlock()
		switch {
		case active:
			m := s.collect(ctx, everything)
			measured = time.Now()
			s.history.add(measured, m)
			s.mu.Lock()
			s.metrics = m
			s.mu.Unlock()
			if !started {
				started = true
				close(s.first)
			}
		case time.Since(measured) >= backgroundEvery && s.graphs != nil && s.graphs(""):
			m := s.collect(ctx, s.graphs)
			measured = time.Now()
			s.history.add(measured, m)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.kick:
		}
	}
}

func (s *Sampler) snapshot() []Metric {
	s.mu.Lock()
	s.lastUsed = time.Now()
	s.mu.Unlock()
	select {
	case <-s.first:
	case <-time.After(5 * time.Second):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.metrics
}

func everything(string) bool { return true }

// collect measures everything. What starts a program or reads a lot is skipped if want finds it unnecessary.
func (s *Sampler) collect(ctx context.Context, want func(prefix string) bool) []Metric {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var out []Metric
	if want("gpu") {
		out = nvidiaMetrics(ctx)
	}

	if p, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(p) > 0 {
		out = append(out, Metric{ID: "cpu.load", Group: "CPU", Label: tr("CPU load"), Unit: "%", Value: num(p[0]), Max: num(100)})
	}
	temps, cpuTemp := platformTemps(ctx)
	extra, lhmTemp := s.lhm.metrics()
	if cpuTemp == nil {
		cpuTemp = lhmTemp
	}
	if cpuTemp != nil {
		out = append(out, *cpuTemp)
	}
	if v, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		out = append(out, Metric{ID: "ram.used", Group: tr("Memory"), Label: "RAM", Unit: "GB", Value: num(float64(v.Total-v.Available) / gib), Max: num(float64(v.Total) / gib)})
	}
	if want("gpu") {
		out = append(out, platformGPU(ctx)...)
	}
	if want("claude.") {
		if cc := s.claude.metrics(time.Now()); cc != nil {
			out = append(out, cc...)
			if want("claude.limit") {
				out = append(out, s.usage.metrics(time.Now())...)
			}
		}
	}
	for _, g := range s.pulls {
		if want(g.forge.id + ".") {
			out = append(out, g.metrics(time.Now())...)
		}
	}
	out = append(out, s.network(ctx)...)
	out = append(out, s.diskSpace(ctx)...)

	now := time.Now()
	out = append(out, Metric{ID: "sys.clock", Group: tr("System"), Label: tr("Clock"), Text: now.Format("15:04")})
	if up, err := host.UptimeWithContext(ctx); err == nil {
		h := up / 3600
		txt := fmt.Sprintf(tr("%d h %d m"), h, up%3600/60)
		if h >= 24 {
			txt = fmt.Sprintf(tr("%d d %d h"), h/24, h%24)
		}
		out = append(out, Metric{ID: "sys.uptime", Group: tr("System"), Label: tr("Uptime"), Text: txt})
	}
	out = append(out, temps...)
	return append(out, extra...)
}

func (s *Sampler) network(ctx context.Context) []Metric {
	c, err := gnet.IOCountersWithContext(ctx, true)
	if err != nil {
		return nil
	}
	var down, up uint64
	for _, n := range c {
		l := strings.ToLower(n.Name)
		if strings.HasPrefix(l, "lo") && !strings.HasPrefix(l, "local area") || strings.Contains(l, "loopback") ||
			strings.HasPrefix(l, "veth") || strings.HasPrefix(l, "docker") || strings.HasPrefix(l, "br-") ||
			strings.HasPrefix(l, "vethernet") || strings.HasPrefix(l, "utun") || strings.HasPrefix(l, "bridge") {
			continue
		}
		down += n.BytesRecv
		up += n.BytesSent
	}
	now := time.Now()
	dt := now.Sub(s.netAt).Seconds()
	d := Metric{ID: "net.down", Group: tr("Network"), Label: "Download", Unit: "MB/s"}
	u := Metric{ID: "net.up", Group: tr("Network"), Label: "Upload", Unit: "MB/s"}
	if dt < 30 && down >= s.netDown && up >= s.netUp {
		d.Value = num(float64(down-s.netDown) / dt / 1e6)
		u.Value = num(float64(up-s.netUp) / dt / 1e6)
	}
	s.netAt, s.netDown, s.netUp = now, down, up
	return []Metric{d, u}
}

func (s *Sampler) diskSpace(ctx context.Context) []Metric {
	if time.Since(s.disksAt) < 30*time.Second && s.disksIn == curLang() {
		return s.disks
	}
	s.disksAt, s.disks, s.disksIn = time.Now(), nil, curLang()
	parts, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, p := range parts {
		if skipMount(p.Mountpoint, p.Fstype) || seen[p.Device] {
			continue
		}
		u, err := disk.UsageWithContext(ctx, p.Mountpoint)
		if err != nil || u.Total < gib {
			continue
		}
		seen[p.Device] = true
		s.disks = append(s.disks, Metric{ID: "disk." + p.Mountpoint, Group: tr("Disks"), Label: tr("Disk ") + p.Mountpoint, Unit: "GB",
			Value: num(float64(u.Used) / gib), Max: num(float64(u.Total) / gib)})
	}
	return s.disks
}

// parseNvidia reads the csv output of nvidia-smi.
func parseNvidia(out string) []Metric {
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, ",")
		if len(f) == 10 {
			for i := range f {
				f[i] = strings.TrimSpace(f[i])
			}
			rows = append(rows, f)
		}
	}
	var ms []Metric
	for i, f := range rows {
		n := func(k int) *float64 {
			v, err := strconv.ParseFloat(f[k], 64)
			if err != nil {
				return nil // for example [N/A]
			}
			return num(v)
		}
		gb := func(k int) *float64 {
			if v := n(k); v != nil {
				return num(*v / 1024)
			}
			return nil
		}
		pre := "GPU"
		if len(rows) > 1 {
			pre = fmt.Sprintf("GPU %d", i+1)
		}
		group := pre + ": " + strings.TrimPrefix(strings.TrimPrefix(f[1], "NVIDIA "), "GeForce ")
		add := func(id, label, unit string, v, max *float64) *Metric {
			ms = append(ms, Metric{ID: "gpu" + f[0] + "." + id, Group: group, Label: label, Unit: unit, Value: v, Max: max})
			return &ms[len(ms)-1]
		}
		name := func(f string) string {
			if strings.HasPrefix(f, "%s-") { // GPU-Temperatur, but GPU-2-Temperatur
				return fmt.Sprintf(f, strings.ReplaceAll(pre, " ", "-"))
			}
			return fmt.Sprintf(f, pre)
		}
		t := add("temp", name(tr("%s temperature")), "°C", n(2), num(100))
		t.Warn, t.Hot = 75, 84
		add("load", name(tr("%s load")), "%", n(3), num(100))
		add("vram", pre+" VRAM", "GB", gb(4), gb(5))
		add("power", name(tr("%s power")), "W", n(6), n(7))
		add("fan", name(tr("%s fan")), "%", n(8), num(100))
		add("clock", name(tr("%s clock speed")), "MHz", n(9), nil)
	}
	return ms
}

func nvidiaMetrics(ctx context.Context) []Metric {
	smi := tools.find("nvidia-smi")
	if smi == "" {
		return nil
	}
	out, err := output(ctx, smi, "--query-gpu=index,name,temperature.gpu,utilization.gpu,memory.used,memory.total,power.draw,power.limit,fan.speed,clocks.gr", "--format=csv,noheader,nounits")
	if err != nil {
		return nil
	}
	return parseNvidia(out)
}

func tempMetric(id, group, label string, v float64) Metric {
	return Metric{ID: id, Group: group, Label: label, Unit: "°C", Value: num(v), Max: num(100), Warn: 85, Hot: 95}
}

// defaultItems is the choice for a phone that has not been set up yet.
func defaultItems(ms []Metric) []Item {
	want := []string{"gpu0.temp", "chip.temp", "cpu.temp", "cpu.load", "gpu0.load", "gpu0.vram", "gpu0.power", "gpu0.fan", "ram.used", "sys.clock"}
	items := []Item{}
	for _, id := range want {
		for _, m := range ms {
			if m.ID == id {
				items = append(items, Item{ID: m.ID, Label: m.Label, Unit: m.Unit, Kind: m.Kind, Big: len(items) == 0})
			}
		}
	}
	return items
}

func sortMetrics(m []Metric) {
	sort.SliceStable(m, func(i, j int) bool { return m[i].Label < m[j].Label })
}

// remeasure measures again at once, so that another language shows immediately.
func (s *Sampler) remeasure() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}
