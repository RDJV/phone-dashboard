//go:build windows || darwin

package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Windows of our own on Windows and the Mac, so that they carry the name and logo of the app instead of
// those of a browser. Every window runs in its own process of the same program: an error in the web
// view must not affect the phones.
//
// Agreements between the two processes: the window reports "ok" when it is visible, "show" brings it
// to the front, and when the app stops, the connection closes and the window with it.

type windowManager struct {
	dir  string // here every window remembers its place
	mu   sync.Mutex
	open map[string]*liveWindow
}

type liveWindow struct {
	in  io.WriteCloser
	url string
}

func newWindows(configDir string) showFunc {
	return (&windowManager{dir: placesDir(configDir), open: map[string]*liveWindow{}}).show
}

// placesDir returns the folder with the remembered places. Up to and including 0.16.0 the folder and its
// files had Dutch names; those are renamed, so that every window stays where it was.
func placesDir(configDir string) string {
	dir := filepath.Join(configDir, "windows")
	if os.Rename(filepath.Join(configDir, "vensters"), dir) != nil {
		return dir
	}
	files, _ := os.ReadDir(dir)
	names := strings.NewReplacer("instellingen", "settings", "scherm-", "screen-", "-staand", "-portrait")
	for _, f := range files {
		os.Rename(filepath.Join(dir, f.Name()), filepath.Join(dir, names.Replace(f.Name())))
	}
	return dir
}

func (w *windowManager) show(v windowSpec) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	allowForeground()
	if o := w.open[v.Key]; o != nil {
		if o.url == v.URL {
			if _, err := io.WriteString(o.in, "show\n"); err == nil {
				return nil
			}
		}
		o.in.Close() // the old window saves its place and closes
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(self, "window", "-title", v.Title, "-state", filepath.Join(w.dir, v.State+".json"), "-pane="+strconv.FormatBool(v.Pane),
		"-width", strconv.Itoa(v.W), "-height", strconv.Itoa(v.H), v.URL)
	c.Env = append(os.Environ(), "TD_LANG="+curLang())
	c.Stderr = log.Writer()
	in, err := c.StdinPipe()
	if err != nil {
		return err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	giveUp := time.AfterFunc(20*time.Second, func() { c.Process.Kill() })
	line, _ := bufio.NewReader(out).ReadString('\n')
	giveUp.Stop()
	if strings.TrimSpace(line) != "ok" {
		c.Process.Kill()
		return fmt.Errorf("could not open the window: %v", c.Wait())
	}
	o := &liveWindow{in, v.URL}
	w.open[v.Key] = o
	go func() {
		c.Wait()
		w.mu.Lock()
		defer w.mu.Unlock()
		if w.open[v.Key] == o {
			delete(w.open, v.Key)
		}
	}()
	return nil
}

// windowArgs are the arguments with which show starts the process of a window.
type windowArgs struct {
	title, state, url string
	pane              bool
	w, h              int
}

func parseWindowArgs(args []string) (a windowArgs) {
	fs := flag.NewFlagSet("window", flag.ExitOnError)
	fs.StringVar(&a.title, "title", "", "title")
	fs.StringVar(&a.state, "state", "", "file with the place of the window")
	fs.BoolVar(&a.pane, "pane", false, "panel without a title bar")
	fs.IntVar(&a.w, "width", 480, "width for the first time")
	fs.IntVar(&a.h, "height", 300, "height for the first time")
	fs.Parse(args)
	a.url = fs.Arg(0)
	if a.state == "" || !strings.HasPrefix(a.url, "http://localhost:") {
		os.Exit(2)
	}
	return a
}

// place is what a window remembers, on Windows in real pixels and on the Mac in points from the bottom left.
type place struct {
	X, Y, W, H int32
	Max        bool `json:",omitempty"`
	Loose      bool `json:",omitempty"` // panel not always on top
}

func loadPlace(path string) (p place, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &p) != nil || p.W < 50 || p.H < 50 {
		return place{}, false
	}
	return p, true
}

func (p place) save(path string) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
