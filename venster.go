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

// Eigen vensters op Windows en de Mac, zodat ze onder de naam en het logo van de app staan in plaats
// van onder een browser. Elk venster draait in een eigen proces van hetzelfde programma: een fout in
// de weergave mag de telefoons niet raken.
//
// Afspraken tussen de twee processen: het venster meldt "ok" als het zichtbaar is, "show" haalt het
// naar voren, en als de app stopt sluit de verbinding en daarmee het venster.

type windowManager struct {
	dir  string // hier onthoudt elk venster zijn plaats
	mu   sync.Mutex
	open map[string]*liveWindow
}

type liveWindow struct {
	in  io.WriteCloser
	url string
}

func newWindows(configDir string) showFunc {
	return (&windowManager{dir: filepath.Join(configDir, "vensters"), open: map[string]*liveWindow{}}).show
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
		o.in.Close() // het oude venster bewaart zijn plaats en sluit
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(self, "venster", "-title", v.Title, "-state", filepath.Join(w.dir, v.State+".json"), "-pane="+strconv.FormatBool(v.Pane),
		"-breed", strconv.Itoa(v.W), "-hoog", strconv.Itoa(v.H), v.URL)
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
		return fmt.Errorf("venster openen mislukt: %v", c.Wait())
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

// windowArgs zijn de argumenten waarmee show het proces van een venster start.
type windowArgs struct {
	title, state, url string
	pane              bool
	w, h              int
}

func parseWindowArgs(args []string) (a windowArgs) {
	fs := flag.NewFlagSet("venster", flag.ExitOnError)
	fs.StringVar(&a.title, "title", "", "titel")
	fs.StringVar(&a.state, "state", "", "bestand met de plaats van het venster")
	fs.BoolVar(&a.pane, "pane", false, "paneel zonder titelbalk")
	fs.IntVar(&a.w, "breed", 480, "breedte voor de eerste keer")
	fs.IntVar(&a.h, "hoog", 300, "hoogte voor de eerste keer")
	fs.Parse(args)
	a.url = fs.Arg(0)
	if a.state == "" || !strings.HasPrefix(a.url, "http://localhost:") {
		os.Exit(2)
	}
	return a
}

// place is wat een venster onthoudt, op Windows in echte pixels en op de Mac in punten vanaf linksonder.
type place struct {
	X, Y, W, H int32
	Max        bool `json:",omitempty"`
	Loose      bool `json:",omitempty"` // paneel niet altijd bovenop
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
