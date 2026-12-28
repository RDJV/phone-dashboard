package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Phone is an Android device as adb sees it.
type Phone struct {
	ID     string
	Serial string
	Model  string
	State  string // device, unauthorized, offline
}

type Phones struct {
	cfg  *Config
	port int
	kick chan struct{}

	mu     sync.Mutex
	list   []Phone
	errs   map[string]string
	opened map[string]string // id -> serial on which the dashboard is open
	apps   map[string]string // id -> version of the Android app, or empty if it is not installed
}

func newPhones(cfg *Config, port int) *Phones {
	return &Phones{cfg: cfg, port: port, kick: make(chan struct{}, 1), errs: map[string]string{}, opened: map[string]string{}, apps: map[string]string{}}
}

// phoneID is a short code for the URL; a serial number can contain odd characters.
func phoneID(serial string) string {
	h := sha256.Sum256([]byte(serial))
	return hex.EncodeToString(h[:4])
}

var reDevice = regexp.MustCompile(`^(\S+)\s+(device|unauthorized|offline)\b(.*)$`)

func parseDevices(out string) (ps []Phone) {
	for _, l := range strings.Split(out, "\n") {
		m := reDevice.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		p := Phone{ID: phoneID(m[1]), Serial: m[1], State: m[2]}
		for _, f := range strings.Fields(m[3]) {
			if v, ok := strings.CutPrefix(f, "model:"); ok {
				p.Model = strings.ReplaceAll(v, "_", " ")
			}
		}
		ps = append(ps, p)
	}
	return
}

func (p *Phones) refresh() {
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

// reopen opens the dashboard again in the next round.
func (p *Phones) reopen(id string) {
	p.mu.Lock()
	delete(p.opened, id)
	p.mu.Unlock()
	p.refresh()
}

func (p *Phones) status() (list []Phone, errs map[string]string, opened map[string]bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	errs, opened = map[string]string{}, map[string]bool{}
	for k, v := range p.errs {
		errs[k] = v
	}
	for k := range p.opened {
		opened[k] = true
	}
	return append([]Phone{}, p.list...), errs, opened
}

// ready reports whether a device can be used over USB.
func (p *Phones) ready(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.ContainsFunc(p.list, func(ph Phone) bool { return ph.ID == id && ph.State == "device" })
}

func (p *Phones) app(id string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.apps[id]
}

var reAppVersion = regexp.MustCompile(`(?m)^\s*versionName=(\d+\.\d+\.\d+)\s*$`)

// askApp asks once per connection which version of the app is on a device.
func (p *Phones) askApp(ctx context.Context, ph Phone) {
	p.mu.Lock()
	_, known := p.apps[ph.ID]
	p.mu.Unlock()
	if known {
		return
	}
	out, err := p.adb(ctx, "-s", ph.Serial, "shell", "dumpsys", "package", androidID)
	if err != nil {
		return
	}
	v := ""
	if m := reAppVersion.FindStringSubmatch(out); m != nil {
		v = m[1]
	}
	p.mu.Lock()
	p.apps[ph.ID] = v
	p.mu.Unlock()
}

const androidID = "io.github.rdjv.phonedashboard"

var errNoCable = errors.New("not connected")

// installApp puts the Android app on a connected device and opens it.
func (p *Phones) installApp(ctx context.Context, id string, apk []byte) error {
	p.mu.Lock()
	i := slices.IndexFunc(p.list, func(ph Phone) bool { return ph.ID == id && ph.State == "device" })
	var serial string
	if i >= 0 {
		serial = p.list[i].Serial
	}
	p.mu.Unlock()
	if serial == "" {
		return errNoCable
	}
	dir, err := os.MkdirTemp("", "phone-dashboard")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "phone-dashboard.apk")
	if err := os.WriteFile(file, apk, 0o600); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	if out, err := output(ctx, tools.find("adb"), "-s", serial, "install", "-r", file); err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) && len(x.Stderr) > 0 {
			out = string(x.Stderr)
		}
		if strings.Contains(out, "INSTALL_FAILED_UPDATE_INCOMPATIBLE") {
			return errors.New(tr("the device has an app with a different signature. Remove that one first."))
		}
		return fmt.Errorf("%w %s", err, strings.TrimSpace(out))
	}
	_, err = p.adb(ctx, "-s", serial, "shell", "am", "start", "-n", androidID+"/.MainActivity")
	p.mu.Lock()
	delete(p.apps, id) // ask again later
	p.mu.Unlock()
	p.refresh()
	return err
}

func (p *Phones) adb(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return output(ctx, tools.find("adb"), args...)
}

func (p *Phones) run(ctx context.Context) {
	t := time.NewTicker(4 * time.Second)
	defer t.Stop()
	for {
		if tools.find("adb") != "" {
			p.sync(ctx)
		}
		select {
		case <-ctx.Done():
			p.closeAll()
			return
		case <-t.C:
		case <-p.kick:
		}
	}
}

func (p *Phones) sync(ctx context.Context) {
	out, err := p.adb(ctx, "devices", "-l")
	if !strings.Contains(out, "List of devices") {
		if ctx.Err() == nil {
			log.Printf("adb devices: %v", err)
		}
		return
	}
	list := parseDevices(out)
	ready := map[string]bool{}
	for _, ph := range list {
		ready[ph.ID] = ph.State == "device"
	}
	p.mu.Lock()
	p.list = list
	for id := range p.opened {
		if !ready[id] {
			delete(p.opened, id) // disconnected: open again later
		}
	}
	for id := range p.apps {
		if !ready[id] {
			delete(p.apps, id)
		}
	}
	p.mu.Unlock()

	for _, ph := range list {
		if ph.State != "device" {
			continue
		}
		p.askApp(ctx, ph)
		c, _ := p.cfg.get(ph.ID)
		p.mu.Lock()
		_, open := p.opened[ph.ID]
		p.mu.Unlock()
		switch {
		case c.Enabled:
			err := p.connect(ctx, ph, !open)
			p.mu.Lock()
			if err != nil {
				p.errs[ph.ID] = err.Error()
				log.Printf("%s: %v", ph.Serial, err)
			} else {
				delete(p.errs, ph.ID)
				p.opened[ph.ID] = ph.Serial
			}
			p.mu.Unlock()
		case open:
			p.disconnect(ctx, ph.Serial)
			p.mu.Lock()
			delete(p.opened, ph.ID)
			delete(p.errs, ph.ID)
			p.mu.Unlock()
		}
	}
}

func (p *Phones) connect(ctx context.Context, ph Phone, open bool) error {
	tcp := fmt.Sprintf("tcp:%d", p.port)
	if _, err := p.adb(ctx, "-s", ph.Serial, "reverse", tcp, tcp); err != nil {
		return errors.New(tr("Connection failed; the phone needs Android 5 or newer."))
	}
	if !open {
		return nil
	}
	p.adb(ctx, "-s", ph.Serial, "shell", "svc", "power", "stayon", "usb")
	// The extra makes the browser reuse the same tab every time.
	_, err := p.adb(ctx, "-s", ph.Serial, "shell", "am", "start", "-a", "android.intent.action.VIEW",
		"-d", fmt.Sprintf("http://localhost:%d/d/%s", p.port, ph.ID),
		"--es", "com.android.browser.application_id", "phone.dashboard")
	if err != nil {
		return errors.New(tr("Could not open the browser on the phone."))
	}
	return nil
}

func (p *Phones) disconnect(ctx context.Context, serial string) {
	p.adb(ctx, "-s", serial, "shell", "svc", "power", "stayon", "false")
	p.adb(ctx, "-s", serial, "reverse", "--remove", fmt.Sprintf("tcp:%d", p.port))
}

func (p *Phones) closeAll() {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, serial := range p.opened {
		p.disconnect(ctx, serial)
	}
}
