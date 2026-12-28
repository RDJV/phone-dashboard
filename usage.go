package main

import (
	"bufio"
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// De abonnementslimieten (5 uur en week) staan niet in de sessiebestanden. We vragen ze
// op met het eigen commando van Claude Code: claude -p "/usage". Dat roept geen model aan
// en kost geen tokens. Aanmelden regelt Claude Code zelf; wij lezen geen inloggegevens.
const (
	usageEvery = 5 * time.Minute
	usageRetry = 10 * time.Minute
	usageStale = 30 * time.Minute
)

type limitRow struct {
	Kind     string    `json:"kind"`  // session, weekly_all, weekly_scoped
	Group    string    `json:"group"` // session, weekly
	Percent  float64   `json:"percent"`
	ResetsAt time.Time `json:"resets_at"`
	Scope    *struct {
		Model *struct {
			DisplayName string `json:"display_name"`
		} `json:"model"`
		Surface *struct {
			DisplayName string `json:"display_name"`
		} `json:"surface"`
	} `json:"scope"`
}

type usageState int

const (
	usageWaiting usageState = iota
	usageOK
	usageNoClaude // programma niet gevonden
	usageNoPlan   // geen abonnement, of niet aangemeld
	usageOld      // versie kent de opties niet
	usageFailed
)

type usageClient struct {
	wanted func() bool // staat er een limiet op een scherm?

	mu    sync.Mutex
	busy  bool
	last  time.Time // laatste poging
	at    time.Time // laatste geslaagde meting
	state usageState
	rows  []limitRow
}

func (u *usageClient) metrics(now time.Time) []Metric {
	u.mu.Lock()
	defer u.mu.Unlock()
	wait := usageEvery
	if u.state != usageOK {
		wait = usageRetry
	}
	for _, r := range u.rows { // na een reset klopt het percentage niet meer
		if !r.ResetsAt.IsZero() && now.After(r.ResetsAt.Add(20*time.Second)) {
			wait = time.Minute
		}
	}
	if !u.busy && now.Sub(u.last) > wait && u.wanted != nil && u.wanted() {
		u.busy, u.last = true, now
		go func() {
			rows, state := fetchUsage()
			u.mu.Lock()
			defer u.mu.Unlock()
			u.busy, u.state = false, state
			if state == usageOK {
				u.rows, u.at = rows, time.Now()
			}
		}()
	}
	if now.Sub(u.at) > usageStale {
		u.rows = nil
	}
	return limitMetrics(u.rows, u.state, now)
}

func (s usageState) text() string {
	switch s {
	case usageNoClaude:
		return tr("Claude Code niet gevonden", "Claude Code not found")
	case usageNoPlan:
		return tr("Claude Code meldt geen abonnementslimieten", "Claude Code reports no plan limits")
	case usageOld:
		return tr("Werk Claude Code bij", "Update Claude Code")
	case usageFailed:
		return tr("Ophalen mislukt", "Could not fetch")
	}
	return tr("Wordt opgehaald", "Fetching")
}

func resetText(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	t = t.Local().Round(time.Minute)
	clock := t.Format("15:04")
	if startOfDay(t) != startOfDay(now) {
		nl := []string{"zo", "ma", "di", "wo", "do", "vr", "za"}
		clock = tr(nl[t.Weekday()], t.Format("Mon")) + " " + clock
	}
	return tr("reset ", "resets ") + clock
}

func limitMetrics(rows []limitRow, state usageState, now time.Time) []Metric {
	const group = "Claude Code"
	one := func(id, label string) Metric {
		m := Metric{ID: id, Group: group, Label: label, Unit: "%", Max: num(100), Warn: 75, Hot: 90}
		if len(rows) == 0 && state != usageWaiting {
			m.Note = state.text()
		}
		return m
	}
	session := one("claude.limit.session", tr("5-uurslimiet", "5-hour limit"))
	week := one("claude.limit.week", tr("Weeklimiet", "Weekly limit"))
	list := Metric{ID: "claude.limits", Group: group, Label: tr("Limieten", "Limits"), Kind: "list", Empty: state.text(), Rows: []Row{}}
	var scoped []Metric
	for _, r := range rows {
		if !r.ResetsAt.IsZero() && now.After(r.ResetsAt) {
			continue
		}
		m := &session
		switch {
		case r.Kind == "session":
		case r.Kind == "weekly_all":
			m = &week
		case r.Group == "weekly" && r.Scope != nil:
			name := ""
			if r.Scope.Model != nil {
				name = r.Scope.Model.DisplayName
			} else if r.Scope.Surface != nil {
				name = r.Scope.Surface.DisplayName
			}
			if name == "" {
				continue
			}
			scoped = append(scoped, one("claude.limit.week."+strings.ToLower(strings.ReplaceAll(name, " ", "-")), week.Label+" "+name))
			m = &scoped[len(scoped)-1]
		default:
			continue
		}
		m.Value, m.Note = num(r.Percent), resetText(r.ResetsAt, now)
		list.Rows = append(list.Rows, Row{Name: m.Label, Sub: m.Note, Value: itoa(int(r.Percent+0.5)) + "%", Share: num(min(r.Percent, 100) / 100)})
	}
	return append([]Metric{session, week, list}, scoped...)
}

// parseUsage zoekt het gestructureerde rapport in de uitvoer van stream-json.
func parseUsage(out string) ([]limitRow, usageState) {
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		var l struct {
			Report *struct {
				RateLimits *struct {
					Limits []json.RawMessage `json:"limits"`
				} `json:"rate_limits"`
			} `json:"usage_report"`
		}
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.Report == nil || l.Report.RateLimits == nil {
			continue
		}
		var rows []limitRow
		for _, raw := range l.Report.RateLimits.Limits {
			var r limitRow
			if json.Unmarshal(raw, &r) == nil { // een onbekende regel mag de rest niet breken
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 {
			return rows, usageOK
		}
	}
	return nil, usageNoPlan
}

func fetchUsage() ([]limitRow, usageState) {
	bin := findClaude()
	if bin == "" {
		return nil, usageNoClaude
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// safe-mode: geen hooks, plugins, MCP-servers of CLAUDE.md van de gebruiker starten.
	c := exec.CommandContext(ctx, bin, "-p", "/usage", "--output-format", "stream-json", "--verbose", "--safe-mode", "--no-session-persistence")
	c.WaitDelay = 2 * time.Second
	c.Dir = claudeWorkDir()
	for _, e := range os.Environ() {
		// Met een API-sleutel kijkt Claude Code niet naar het abonnement.
		if !strings.HasPrefix(e, "ANTHROPIC_API_KEY=") && !strings.HasPrefix(e, "CLAUDECODE=") {
			c.Env = append(c.Env, e)
		}
	}
	hide(c)
	var stderr strings.Builder
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		log.Printf("claude /usage: %v %.200s", err, stderr.String())
		if strings.Contains(stderr.String(), "unknown option") {
			return nil, usageOld
		}
		return nil, usageFailed
	}
	return parseUsage(string(out))
}

// claudeWorkDir is een eigen, lege map. De tijdelijke map kan van iedereen zijn, en Claude Code kan
// instellingen lezen uit de map waarin het start.
func claudeWorkDir() string {
	if d, err := os.UserCacheDir(); err == nil {
		d = filepath.Join(d, "telefoon-dashboard", "claude")
		if os.MkdirAll(d, 0o700) == nil {
			return d
		}
	}
	return os.TempDir()
}

// findClaude zoekt het programma: op het PATH, op de vaste installatieplek, of het
// exemplaar dat in de VS Code-extensie zit.
func findClaude() string {
	if p := tools.find("claude"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	exe := "claude"
	if runtime.GOOS == "windows" {
		exe = "claude.exe"
	}
	if p := filepath.Join(home, ".local", "bin", exe); isFile(p) {
		return p
	}
	best, bestAt := "", time.Time{}
	for _, ed := range []string{".vscode", ".vscode-insiders", ".cursor", ".vscode-server"} {
		exts, _ := filepath.Glob(filepath.Join(home, ed, "extensions", "anthropic.claude-code-*"))
		for _, x := range exts {
			for _, pat := range []string{"resources/native-binary", "resources/native-binaries/*", "resources/*", "resources"} {
				ms, _ := filepath.Glob(filepath.Join(x, filepath.FromSlash(pat), exe))
				for _, m := range ms {
					if s, err := os.Stat(m); err == nil && !s.IsDir() && s.ModTime().After(bestAt) {
						best, bestAt = m, s.ModTime()
					}
				}
			}
		}
	}
	return best
}

func isFile(p string) bool {
	s, err := os.Stat(p)
	return err == nil && !s.IsDir()
}
