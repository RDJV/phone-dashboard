package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// output voert een programma uit. WaitDelay is nodig omdat "adb" een
// achtergrondproces kan starten dat de uitvoer openhoudt.
func output(ctx context.Context, name string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, name, args...)
	c.WaitDelay = 2 * time.Second
	hide(c)
	b, err := c.Output()
	return string(b), err
}

// startAndWait wacht tot een programma zijn opdracht heeft doorgegeven aan een venster dat al
// open is. Was er nog geen venster, dan blijft het programma draaien en gaan we na een tijd verder.
func startAndWait(ctx context.Context, c *exec.Cmd) {
	if c.Start() != nil {
		return
	}
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	select {
	case <-done:
		time.Sleep(400 * time.Millisecond) // het venster moet nog actief worden
	case <-ctx.Done():
	}
}

type toolCache struct {
	mu   sync.Mutex
	path map[string]string
	next map[string]time.Time
}

var tools = toolCache{path: map[string]string{}, next: map[string]time.Time{}}

// find zoekt een hulpprogramma en probeert het elke 10 seconden opnieuw als het
// ontbreekt, zodat je het kunt installeren terwijl het programma draait.
func (t *toolCache) find(name string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if p := t.path[name]; p != "" {
		return p
	}
	if time.Now().Before(t.next[name]) {
		return ""
	}
	t.next[name] = time.Now().Add(10 * time.Second)
	if p, err := exec.LookPath(name); err == nil {
		t.path[name] = p
		return p
	}
	exe := name
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	dirs := toolDirs()
	if self, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(self), filepath.Join(filepath.Dir(self), "platform-tools"))
	}
	for _, d := range dirs {
		p := filepath.Join(d, exe)
		if s, err := os.Stat(p); err == nil && !s.IsDir() {
			t.path[name] = p
			return p
		}
	}
	return ""
}

// forget laat find meteen opnieuw zoeken.
func (t *toolCache) forget(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.path, name)
	delete(t.next, name)
}

var (
	reGPUUtil = regexp.MustCompile(`"Device Utilization %"\s*=\s*(\d+)`)
	reGPUMem  = regexp.MustCompile(`"In use system memory"\s*=\s*(\d+)`)
)

// parseIoreg haalt GPU-belasting en -geheugen van een Mac uit ioreg.
func parseIoreg(out string) (ms []Metric) {
	if m := reGPUUtil.FindStringSubmatch(out); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		ms = append(ms, Metric{ID: "gpu0.load", Group: "GPU", Label: tr("GPU belasting", "GPU load"), Unit: "%", Value: num(v), Max: num(100)})
	}
	if m := reGPUMem.FindStringSubmatch(out); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		ms = append(ms, Metric{ID: "gpu0.mem", Group: "GPU", Label: tr("GPU geheugen", "GPU memory"), Unit: "GB", Value: num(v / gib)})
	}
	return
}
