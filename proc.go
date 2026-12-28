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

// output runs a program. WaitDelay is needed because "adb" can start a
// background process that keeps the output open.
func output(ctx context.Context, name string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, name, args...)
	c.WaitDelay = 2 * time.Second
	hide(c)
	b, err := c.Output()
	return string(b), err
}

// startAndWait waits until a program has passed its command on to a window that is already
// open. If there was no window yet, the program keeps running and we go on after a while.
func startAndWait(ctx context.Context, c *exec.Cmd) {
	if c.Start() != nil {
		return
	}
	done := make(chan struct{})
	go func() { c.Wait(); close(done) }()
	select {
	case <-done:
		time.Sleep(400 * time.Millisecond) // the window still has to become active
	case <-ctx.Done():
	}
}

type toolCache struct {
	mu   sync.Mutex
	path map[string]string
	next map[string]time.Time
}

var tools = toolCache{path: map[string]string{}, next: map[string]time.Time{}}

// find looks for a helper program and tries again every 10 seconds if it is
// missing, so that it can be installed while the program is running.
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

// forget makes find look again at once.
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

// parseIoreg gets the GPU load and memory of a Mac from ioreg.
func parseIoreg(out string) (ms []Metric) {
	if m := reGPUUtil.FindStringSubmatch(out); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		ms = append(ms, Metric{ID: "gpu0.load", Group: "GPU", Label: tr("GPU load"), Unit: "%", Value: num(v), Max: num(100)})
	}
	if m := reGPUMem.FindStringSubmatch(out); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		ms = append(ms, Metric{ID: "gpu0.mem", Group: "GPU", Label: tr("GPU memory"), Unit: "GB", Value: num(v / gib)})
	}
	return
}
