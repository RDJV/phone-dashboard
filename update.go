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

// Bijwerken gaat in twee stappen. Het programma kijkt of er een nieuwere release is en controleert de
// handtekening. Pas als de gebruiker op Bijwerken klikt, haalt het die op, wisselt het de bestanden om
// en start het de nieuwe versie. Meldt die zich niet, dan komt de oude terug.

const releasesURL = "https://github.com/RDJV/phone-dashboard/releases"

// updateKey is het publieke deel van de sleutel waarmee releases zijn ondertekend; zie tools/sign.
//
//go:embed update.pub
var updateKey string

// updateFailedFlag krijgt de oude versie mee als de nieuwe niet startte.
const updateFailedFlag = "update-mislukt"

type updater struct {
	url, key, current string
	file              string      // het bestand in de release voor dit systeem
	target            string      // wat er vervangen wordt: de exe, of de app op een Mac; leeg = met de hand
	auto              func() bool // mag het uit zichzelf kijken?
	stop              func()      // sluit het programma netjes af
	probe             func(exe string) (string, error)
	kick              chan struct{} // de gebruiker zette het kijken aan

	mu       sync.Mutex
	latest   string // nieuwere versie met een goede handtekening
	sum      string // controlesom van file daarin
	checking bool
	checked  bool // er is minstens een keer met succes gekeken
	busy     bool
	err      string // van het bijwerken
	checkErr string // van de knop Nu kijken
	swapped  bool   // de bestanden zijn omgewisseld; na het afsluiten start de nieuwe versie
}

// updateView is wat het instellingenscherm ervan ziet.
type updateView struct {
	Latest   string `json:"latest"`
	Self     bool   `json:"self"` // kan met een klik
	Move     bool   `json:"move"` // Mac: eerst naar Programma's slepen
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

// updateTarget bepaalt wat er vervangen wordt. Op Linux is dat niets: daar draait het programma als een
// dienst die zichzelf bewust niet kan wijzigen.
func updateTarget(goos, exe string) (file, target string) {
	switch goos {
	case "windows":
		return "phone-dashboard.exe", exe
	case "darwin":
		file = "phone-dashboard-mac.zip"
		app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
		// Een app die nog in Downloads staat, draait macOS vanaf een tijdelijke plek die alleen-lezen is.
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

// run kijkt bij het starten en daarna elke dag.
func (u *updater) run(ctx context.Context) {
	go u.tidy(ctx)
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if u.auto() {
			if err := u.check(ctx); err != nil && ctx.Err() == nil {
				log.Printf("kijken naar een nieuwe versie: %v", err) // vaak gewoon geen internet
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

// look is de knop Nu kijken; anders dan bij run ziet de gebruiker een fout.
func (u *updater) look() {
	go func() {
		err := u.check(context.Background())
		u.mu.Lock()
		defer u.mu.Unlock()
		u.checkErr = ""
		if err != nil {
			log.Printf("kijken naar een nieuwe versie: %v", err)
			u.checkErr = tr("Kijken naar een nieuwe versie is niet gelukt. Heb je internet?", "Could not check for a new version. Are you online?")
		}
	}()
}

var (
	reRelease   = regexp.MustCompile(`/releases/tag/v(\d{1,4}\.\d{1,4}\.\d{1,4})$`)
	errNotFound = errors.New("niet gevonden")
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

// find geeft de nieuwste versie als die nieuwer is dan deze en een goede handtekening heeft.
func (u *updater) find(ctx context.Context) (latest, sum string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Het adres /latest verwijst door naar de nieuwste release. Meer dan dit verzoek stuurt het programma niet.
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
		return "", "", fmt.Errorf("onverwacht antwoord: %s", r.Status)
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
		log.Printf("versie %s is nog niet ondertekend", v)
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if err := release.Verify(u.key, v, sums, sig); err != nil {
		return "", "", fmt.Errorf("versie %s: %w", v, err)
	}
	if u.file != "" {
		if sum = sumOf(sums, u.file); sum == "" {
			return "", "", fmt.Errorf("versie %s bevat %s niet", v, u.file)
		}
	}
	return v, sum, nil
}

// get haalt een bestand uit een release.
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
		err = fmt.Errorf("%s is te groot", name)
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

// start is de knop Bijwerken; een tweede klik doet niets.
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
			log.Printf("versie %s staat klaar; opnieuw starten", v)
			u.mu.Lock()
			u.swapped = true
			u.mu.Unlock()
			u.stop()
			return
		}
		log.Printf("bijwerken naar %s: %v", v, err)
		u.mu.Lock()
		defer u.mu.Unlock()
		u.busy, u.err = false, err.Error()
	}()
}

// stage staat naast het programma: hernoemen kan alleen binnen dezelfde schijf.
func (u *updater) stage() string {
	return filepath.Join(filepath.Dir(u.target), ".phone-dashboard-update")
}

func (u *updater) oldPath() string { return filepath.Join(u.stage(), "old", filepath.Base(u.target)) }

// install zet de nieuwe versie op de plek van de oude; de oude blijft bewaard in stage.
func (u *updater) install(v, sum string) error {
	noWrite := func(err error) error {
		log.Print(err)
		return fmt.Errorf(tr("het programma mag niet schrijven in %s", "the program is not allowed to write in %s"), filepath.Dir(u.target))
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
		return fmt.Errorf(tr("downloaden mislukt: %w", "download failed: %w"), err)
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != sum {
		return errors.New(tr("het gedownloade bestand klopt niet en is niet gebruikt", "the downloaded file is not the expected one and was not used"))
	}
	if strings.HasSuffix(u.file, ".zip") {
		err = unpackApp(b, fresh)
	} else {
		err = os.WriteFile(fresh, b, 0o755)
	}
	if err != nil {
		return fmt.Errorf(tr("uitpakken mislukt: %w", "unpacking failed: %w"), err)
	}
	// Start hem een keer op proef: dan is zeker dat hij op deze computer werkt.
	if got, err := u.probe(programIn(fresh)); err != nil || got != v {
		log.Printf("proefstart: versie %q, %v", got, err)
		return errors.New(tr("de nieuwe versie start niet op deze computer", "the new version does not start on this computer"))
	}
	if err := rename(u.target, u.oldPath()); err != nil {
		return noWrite(err)
	}
	if err := rename(fresh, u.target); err != nil {
		if back := rename(u.oldPath(), u.target); back != nil {
			log.Printf("oude versie terugzetten: %v", back)
			ok = true // laat de oude versie dan staan
		}
		return noWrite(err)
	}
	ok = true
	return nil
}

// programIn geeft het uitvoerbare bestand: de exe zelf, of dat in de Mac-app.
func programIn(target string) string {
	if strings.HasSuffix(target, ".app") {
		return filepath.Join(target, "Contents", "MacOS", "phone-dashboard")
	}
	return target
}

// rename probeert het een paar keer: Windows houdt een nieuw bestand soms even vast voor een virusscan.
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

// unpackApp pakt de Mac-app uit een release uit als dir; de naam die de gebruiker de app gaf blijft zo.
func unpackApp(b []byte, dir string) error {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	for _, f := range z.File {
		_, name, _ := strings.Cut(f.Name, "/") // zonder "Phone Dashboard.app"
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		if !filepath.IsLocal(name) || !f.Mode().IsRegular() {
			return fmt.Errorf("onverwacht bestand %q", f.Name)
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

// finish loopt als het programma verder al is afgesloten en zijn poorten vrij zijn. Het start de nieuwe
// versie en wacht tot die antwoordt; anders zet het de oude terug.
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
			log.Printf("versie %s draait", v)
			return
		}
		err = errors.New("geen antwoord")
		kill()
	}
	log.Printf("versie %s start niet (%v); de oude komt terug", v, err)
	if err := rename(u.target, filepath.Join(u.stage(), "new", filepath.Base(u.target))); err != nil {
		log.Printf("nieuwe versie weghalen: %v", err)
		return
	}
	if err := rename(u.oldPath(), u.target); err != nil {
		log.Printf("oude versie terugzetten: %v", err)
		return
	}
	allowForeground()
	if _, err := startProgram(u.target, append([]string{"-" + updateFailedFlag}, args...)); err != nil {
		log.Printf("oude versie starten: %v", err)
	}
}

// answers wacht tot het instellingenscherm van versie v antwoordt.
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

// tidy ruimt de vorige versie op. Pas na een tijd: tot dan kan het vorige proces hem nog terugzetten.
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
		log.Printf("vorige versie opruimen: %v", err)
	}
}
