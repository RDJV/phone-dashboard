package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"phone-dashboard/internal/release"
)

// Updating takes two steps. The program looks whether there is a newer release and checks the signature.
// Only when the user clicks Update does it download the release, swap the files and start the new
// version. If that one does not answer, the old one comes back.

const releasesURL = "https://github.com/RDJV/phone-dashboard/releases"

// updateKey is the public part of the key that signs releases; see tools/sign.
//
//go:embed update.pub
var updateKey string

// updateFailedFlag is passed to the old version when the new one did not start.
const updateFailedFlag = "update-failed"

type updater struct {
	url, key, current string
	file              string      // the file in the release for this system
	target            string      // what gets replaced: the exe, or the app on a Mac; empty = by hand
	auto              func() bool // may it look by itself?
	stop              func()      // shuts the program down properly
	probe             func(exe string) (string, error)
	kick              chan struct{} // the user turned looking on

	mu       sync.Mutex
	latest   string // newer version with a good signature
	sum      string // checksum of its file
	checking bool
	checked  bool // looked successfully at least once
	busy     bool
	err      string // of updating
	checkErr string // of the Check now button
	swapped  bool   // the files have been swapped; the new version starts after shutting down
}

// updateView is what the settings page sees of it.
type updateView struct {
	Latest   string `json:"latest"`
	Self     bool   `json:"self"` // possible with one click
	Move     bool   `json:"move"` // Mac: drag it to Applications first
	Auto     bool   `json:"auto"`
	Checking bool   `json:"checking"`
	Checked  bool   `json:"checked"`
	Busy     bool   `json:"busy"`
	Error    string `json:"error"`
	CheckErr string `json:"checkError"`
	Notes    string `json:"notes"`
}

func newUpdater(auto func() bool, stop func()) *updater {
	u := &updater{url: releasesURL, key: updateKey, current: version, auto: auto, stop: stop, probe: probeVersion, kick: make(chan struct{}, 1)}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err == nil {
		u.file, u.target = updateTarget(runtime.GOOS, exe)
	}
	return u
}

// updateTarget decides what gets replaced. On Linux that is nothing: there the program runs as a service
// that cannot change itself, on purpose.
func updateTarget(goos, exe string) (file, target string) {
	switch goos {
	case "windows":
		return "phone-dashboard.exe", exe
	case "darwin":
		file = "phone-dashboard-mac.zip"
		app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
		// macOS runs an app that is still in Downloads from a temporary place that is read-only.
		if strings.HasSuffix(app, ".app") && !strings.Contains(filepath.ToSlash(app), "/AppTranslocation/") {
			target = app
		}
	}
	return
}

func (u *updater) status() updateView {
	u.mu.Lock()
	defer u.mu.Unlock()
	v := updateView{Latest: u.latest, Self: u.target != "", Move: u.file != "" && u.target == "", Auto: u.auto(), Checking: u.checking, Checked: u.checked, Busy: u.busy, Error: u.err, CheckErr: u.checkErr}
	if u.latest != "" {
		v.Notes = u.url + "/tag/v" + u.latest
	}
	return v
}

// run looks at the start and then every day.
func (u *updater) run(ctx context.Context) {
	go u.tidy(ctx)
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if u.auto() {
			if err := u.check(ctx); err != nil && ctx.Err() == nil {
				log.Printf("looking for a new version: %v", err) // often just no internet
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-u.kick:
		}
	}
}

// look is the Check now button; unlike with run, the user sees an error.
func (u *updater) look() {
	go func() {
		err := u.check(context.Background())
		u.mu.Lock()
		defer u.mu.Unlock()
		u.checkErr = ""
		if err != nil {
			log.Printf("looking for a new version: %v", err)
			u.checkErr = tr("Could not check for a new version. Are you online?")
		}
	}()
}

var (
	reRelease   = regexp.MustCompile(`/releases/tag/v(\d{1,4}\.\d{1,4}\.\d{1,4})$`)
	errNotFound = errors.New("not found")
)

func (u *updater) check(ctx context.Context) error {
	u.mu.Lock()
	if u.checking || u.busy {
		u.mu.Unlock()
		return nil
	}
	u.checking = true
	u.mu.Unlock()
	latest, sum, err := u.find(ctx)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.checking = false
	if err == nil {
		u.latest, u.sum, u.checked = latest, sum, true
	}
	return err
}

// find returns the newest version if it is newer than this one and has a good signature.
func (u *updater) find(ctx context.Context) (latest, sum string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// The address /latest redirects to the newest release. The program sends nothing more than this request.
	req, err := http.NewRequestWithContext(ctx, "HEAD", u.url+"/latest", nil)
	if err != nil {
		return "", "", err
	}
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Do(req)
	if err != nil {
		return "", "", err
	}
	r.Body.Close()
	m := reRelease.FindStringSubmatch(r.Header.Get("Location"))
	if m == nil {
		return "", "", fmt.Errorf("unexpected answer: %s", r.Status)
	}
	v := m[1]
	if !newer(v, u.current) {
		return "", "", nil
	}
	sums, err := u.get(ctx, v, "SHA256SUMS", 1<<16)
	if err != nil {
		return "", "", err
	}
	sig, err := u.get(ctx, v, "SHA256SUMS.sig", 1<<10)
	if errors.Is(err, errNotFound) {
		log.Printf("version %s is not signed yet", v)
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if err := release.Verify(u.key, v, sums, sig); err != nil {
		return "", "", fmt.Errorf("version %s: %w", v, err)
	}
	if u.file != "" {
		if sum = sumOf(sums, u.file); sum == "" {
			return "", "", fmt.Errorf("version %s does not contain %s", v, u.file)
		}
	}
	return v, sum, nil
}

// get fetches a file from a release.
func (u *updater) get(ctx context.Context, v, name string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u.url+"/download/v"+v+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%s: %w", name, errNotFound)
	}
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", name, r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("%s is too big", name)
	}
	return b, err
}

func sumOf(sums []byte, name string) string {
	for l := range strings.Lines(string(sums)) {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
			return f[0]
		}
	}
	return ""
}

func newer(a, b string) bool {
	parse := func(s string) (n [3]int) {
		for i, p := range strings.SplitN(s, ".", 3) {
			n[i], _ = strconv.Atoi(p)
		}
		return
	}
	x, y := parse(a), parse(b)
	return slices.Compare(x[:], y[:]) > 0
}

// start is the Update button; a second click does nothing.
func (u *updater) start() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.latest == "" || u.target == "" || u.busy {
		return
	}
	u.busy, u.err = true, ""
	v, sum := u.latest, u.sum
	go func() {
		err := u.install(v, sum)
		if err == nil {
			log.Printf("version %s is ready; restarting", v)
			u.mu.Lock()
			u.swapped = true
			u.mu.Unlock()
			u.stop()
			return
		}
		log.Printf("updating to %s: %v", v, err)
		u.mu.Lock()
		defer u.mu.Unlock()
		u.busy, u.err = false, err.Error()
	}()
}

// stage is next to the program: renaming only works within the same disk.
func (u *updater) stage() string {
	return filepath.Join(filepath.Dir(u.target), ".phone-dashboard-update")
}

func (u *updater) oldPath() string { return filepath.Join(u.stage(), "old", filepath.Base(u.target)) }

// install puts the new version in the place of the old one; the old one is kept in stage.
func (u *updater) install(v, sum string) error {
	noWrite := func(err error) error {
		log.Print(err)
		return fmt.Errorf(tr("the program is not allowed to write in %s"), filepath.Dir(u.target))
	}
	if err := os.RemoveAll(u.stage()); err != nil {
		return noWrite(err)
	}
	fresh := filepath.Join(u.stage(), "new", filepath.Base(u.target))
	for _, d := range []string{filepath.Dir(fresh), filepath.Dir(u.oldPath())} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return noWrite(err)
		}
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(u.stage())
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	b, err := u.get(ctx, v, u.file, 64<<20)
	if err != nil {
		return fmt.Errorf(tr("download failed: %w"), err)
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != sum {
		return errors.New(tr("the downloaded file is not the expected one and was not used"))
	}
	if strings.HasSuffix(u.file, ".zip") {
		err = unpackApp(b, fresh)
	} else {
		err = os.WriteFile(fresh, b, 0o755)
	}
	if err != nil {
		return fmt.Errorf(tr("unpacking failed: %w"), err)
	}
	// Start it once as a trial: then it is certain that it works on this computer.
	if got, err := u.probe(programIn(fresh)); err != nil || got != v {
		log.Printf("trial start: version %q, %v", got, err)
		return errors.New(tr("the new version does not start on this computer"))
	}
	if err := rename(u.target, u.oldPath()); err != nil {
		return noWrite(err)
	}
	if err := rename(fresh, u.target); err != nil {
		if back := rename(u.oldPath(), u.target); back != nil {
			log.Printf("putting the old version back: %v", back)
			ok = true // leave the old version there
		}
		return noWrite(err)
	}
	ok = true
	return nil
}

// programIn returns the executable: the exe itself, or the one in the Mac app.
func programIn(target string) string {
	if strings.HasSuffix(target, ".app") {
		return filepath.Join(target, "Contents", "MacOS", "phone-dashboard")
	}
	return target
}

// rename tries a few times: Windows sometimes holds on to a new file for a virus scan.
func rename(from, to string) (err error) {
	for range 20 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

func probeVersion(exe string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, exe, "-version")
	hide(c)
	out, err := c.Output()
	return strings.TrimSpace(string(out)), err
}

// unpackApp unpacks the Mac app from a release as dir; the name the user gave the app stays.
func unpackApp(b []byte, dir string) error {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	for _, f := range z.File {
		_, name, _ := strings.Cut(f.Name, "/") // without "Phone Dashboard.app"
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		if !filepath.IsLocal(name) || !f.Mode().IsRegular() {
			return fmt.Errorf("unexpected file %q", f.Name)
		}
		to := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(in, 64<<20))
		in.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, data, f.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

// finish runs once the rest of the program has shut down and its ports are free. It starts the new
// version and waits until that answers; otherwise it puts the old one back.
func (u *updater) finish(args []string) {
	u.mu.Lock()
	swapped, v := u.swapped, u.latest
	u.mu.Unlock()
	if !swapped {
		return
	}
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool {
		return strings.TrimLeft(a, "-") == "no-window" || strings.TrimLeft(a, "-") == updateFailedFlag
	})
	allowForeground()
	kill, err := startProgram(u.target, args)
	if err == nil {
		if answers(v, 45*time.Second) {
			log.Printf("version %s is running", v)
			return
		}
		err = errors.New("no answer")
		kill()
	}
	log.Printf("version %s does not start (%v); the old one comes back", v, err)
	if err := rename(u.target, filepath.Join(u.stage(), "new", filepath.Base(u.target))); err != nil {
		log.Printf("removing the new version: %v", err)
		return
	}
	if err := rename(u.oldPath(), u.target); err != nil {
		log.Printf("putting the old version back: %v", err)
		return
	}
	allowForeground()
	if _, err := startProgram(u.target, append([]string{"-" + updateFailedFlag}, args...)); err != nil {
		log.Printf("starting the old version: %v", err)
	}
}

// answers waits until the settings page of version v answers.
func answers(v string, wait time.Duration) bool {
	c := http.Client{Timeout: time.Second}
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		for p := firstSettingsPort; p < firstSettingsPort+portTries; p++ {
			r, err := c.Get(fmt.Sprintf("http://localhost:%d/api/ping", p))
			if err != nil {
				continue
			}
			b, _ := io.ReadAll(io.LimitReader(r.Body, 100))
			r.Body.Close()
			if string(b) == programName+" "+v {
				return true
			}
		}
	}
	return false
}

// tidy removes the previous version. Only after a while: until then the previous process may still put it back.
func (u *updater) tidy(ctx context.Context) {
	if u.target == "" {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(90 * time.Second):
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if _, err := os.Stat(u.stage()); err != nil || u.busy {
		return
	}
	if err := os.RemoveAll(u.stage()); err != nil {
		log.Printf("removing the previous version: %v", err)
	}
}
