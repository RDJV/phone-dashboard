package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// localApp is een app met een telefoon in de instellingen, zonder dat er iets draait.
func localApp(t *testing.T) (a *App, config string, quits *int) {
	t.Helper()
	config = filepath.Join(t.TempDir(), "config.json")
	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.set("abc", DeviceConfig{Serial: "s", Name: "Test", Items: []Item{}}); err != nil {
		t.Fatal(err)
	}
	first := make(chan struct{})
	close(first)
	quits = new(int)
	a = &App{
		cfg:     cfg,
		sampler: &Sampler{claude: newClaude(""), first: first, kick: make(chan struct{}, 1)},
		phones:  newPhones(cfg, firstDisplayPort),
		adb:     &adbInstaller{},
		update:  &updater{auto: cfg.updateCheck, kick: make(chan struct{}, 1), url: "http://127.0.0.1:1"},
		opener:  &opener{},
		hook:    newClaudeHook(""),
		quit:    func() { *quits++ },
	}
	a.bt = newBluetooth(cfg, nil, a.displayRoutes(), a.phones.ready)
	return a, config, quits
}

func ask(h http.Handler, method, host, path, header string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader("{}"))
	if header != "" {
		r.Header.Set("X-Dashboard", header)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// settingsAPI leest de routes uit de code, zodat een nieuwe route vanzelf wordt meegetest.
func settingsAPI(t *testing.T) (read, write [][2]string) {
	t.Helper()
	b, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	_, src, ok := strings.Cut(string(b), "func (a *App) settingsRoutes()")
	if !ok {
		t.Fatal("settingsRoutes niet gevonden")
	}
	for _, m := range regexp.MustCompile(`m\.Handle(?:Func)?\("([^"]*)"`).FindAllStringSubmatch(src, -1) {
		method, path, ok := strings.Cut(m[1], " ")
		if !ok {
			t.Errorf("route %q heeft geen methode", m[1])
			continue
		}
		path = strings.NewReplacer("{$}", "", "{id}", "abc", "{lang}", "de").Replace(path)
		if method == "GET" {
			read = append(read, [2]string{method, path})
		} else {
			write = append(write, [2]string{method, path})
		}
	}
	if len(read) < 3 || len(write) < 7 {
		t.Fatalf("te weinig routes gevonden: %v %v", read, write)
	}
	return
}

func TestOnlyLocalHostnames(t *testing.T) {
	a, _, _ := localApp(t)
	for name, x := range map[string]struct {
		h    http.Handler
		path string
	}{
		"instellingen": {newServer(a.settingsRoutes()).Handler, "/api/ping"},
		"telefoon":     {newServer(a.displayRoutes()).Handler, "/stats/abc"},
	} {
		for host, want := range map[string]int{
			"localhost:8790": 200, "127.0.0.1:8790": 200,
			"evil.example": 403, "evil.example:8790": 403, "localhost.evil.example:8790": 403, "192.168.1.2:8790": 403,
		} {
			if got := ask(x.h, "GET", host, x.path, "").Code; got != want {
				t.Errorf("%s via %s: %d, verwacht %d", name, host, got, want)
			}
		}
	}
}

func TestWritingNeedsHeader(t *testing.T) {
	a, config, quits := localApp(t)
	h := newServer(a.settingsRoutes()).Handler
	before, _ := os.ReadFile(config)
	_, write := settingsAPI(t)
	for _, r := range write {
		for _, header := range []string{"", "0"} {
			if got := ask(h, r[0], "localhost:8790", r[1], header).Code; got != http.StatusForbidden {
				t.Errorf("%s %s met header %q: %d", r[0], r[1], header, got)
			}
		}
	}
	after, _ := os.ReadFile(config)
	if string(before) != string(after) || *quits != 0 {
		t.Error("een geweigerd verzoek heeft toch iets gewijzigd")
	}
	// Met de header werkt het wel, anders bewijst het bovenstaande niets.
	if ask(h, "DELETE", "localhost:8790", "/api/device/abc", "1").Code != 204 || ask(h, "POST", "localhost:8790", "/api/quit", "1").Code != 204 {
		t.Error("met header hoort het te lukken")
	}
	if _, ok := a.cfg.get("abc"); ok || *quits != 1 {
		t.Error("met header is er niets gebeurd")
	}
}

func TestPhoneCannotReachSettings(t *testing.T) {
	a, _, quits := localApp(t)
	h := newServer(a.displayRoutes()).Handler
	read, write := settingsAPI(t)
	for _, r := range append(read, write...) {
		if got := ask(h, r[0], "localhost:8765", r[1], "1").Code; got != http.StatusNotFound {
			t.Errorf("%s %s op de telefoonpoort: %d", r[0], r[1], got)
		}
	}
	if *quits != 0 {
		t.Error("de telefoon kan het programma stoppen")
	}
}

func TestListensOnLoopback(t *testing.T) {
	l, port := listenRange(firstDisplayPort + 1000)
	if l == nil {
		t.Skip("geen vrije poort")
	}
	defer l.Close()
	if a := l.Addr().(*net.TCPAddr); !a.IP.IsLoopback() || a.Port != port {
		t.Errorf("luistert op %s", a)
	}
	// Alle listeners moeten via listenLocal lopen.
	files, _ := filepath.Glob("*.go")
	n := 0
	for _, f := range files {
		if b, _ := os.ReadFile(f); !strings.HasSuffix(f, "_test.go") {
			n += strings.Count(string(b), "net.Listen") - strings.Count(string(b), "net.Listener")
			n += strings.Count(string(b), "ListenAndServe")
		}
	}
	if n != 1 {
		t.Errorf("%d keer net.Listen in de code, verwacht 1 (in listenLocal)", n)
	}
}

func TestFraming(t *testing.T) {
	a, _, _ := localApp(t)
	csp := func(h http.Handler, path string) string {
		return ask(newServer(h).Handler, "GET", "localhost:8790", path, "").Header().Get("Content-Security-Policy")
	}
	if got := csp(a.settingsRoutes(), "/"); got != "frame-ancestors 'none'" {
		t.Errorf("instellingen: %q", got)
	}
	if got := csp(a.displayRoutes(), "/d/abc"); got != "frame-ancestors http://localhost:* http://127.0.0.1:*" {
		t.Errorf("telefoonscherm: %q", got)
	}
}

func TestVersion(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(version) {
		t.Errorf("VERSION bevat %q", version)
	}
}

func TestPane(t *testing.T) {
	a, _, _ := localApp(t)
	h := newServer(a.settingsRoutes()).Handler
	post := func(path string) int { return ask(h, "POST", "localhost:8790", path, "1").Code }
	if got := post("/api/device/abc/pane"); got != http.StatusNotImplemented {
		t.Errorf("zonder eigen vensters: %d", got)
	}
	var got []string
	fail := false
	a.displayPort = 8766
	a.show = func(v windowSpec) error {
		got = []string{v.Key, v.Title, v.URL, strconv.FormatBool(v.Pane), v.State, fmt.Sprint(v.W, "x", v.H)}
		if fail {
			return errors.New("kapot")
		}
		return nil
	}
	if c := post("/api/device/abc/pane"); c != http.StatusNoContent {
		t.Errorf("paneel: %d", c)
	}
	if want := []string{"scherm-abc", "Phone Dashboard – Test", "http://localhost:8766/d/abc?venster=telefoon", "true", "scherm-abc", "480x300"}; !slices.Equal(got, want) {
		t.Errorf("paneel: %q", got)
	}
	post("/api/device/abc/pane?vorm=tablet&staand=1")
	if want := []string{"http://localhost:8766/d/abc?venster=tablet&staand", "true", "scherm-abc-tablet-staand", "500x800"}; !slices.Equal(got[2:], want) || got[0] != "scherm-abc" {
		t.Errorf("tablet: %q", got)
	}
	if post("/api/device/abc/pane?vorm=../x"); got[4] != "scherm-abc" {
		t.Errorf("onbekende vorm: %q", got)
	}
	// De sleutel wordt een bestandsnaam, dus alleen bekende toestellen tellen.
	got = nil
	if c := post("/api/device/..%5C..%5Cx/pane"); c != http.StatusNotFound || got != nil {
		t.Errorf("onbekend toestel: %d %q", c, got)
	}
	fail = true
	if c := post("/api/device/abc/pane"); c != http.StatusInternalServerError {
		t.Errorf("mislukt venster: %d", c)
	}
	fail = false
	a.settingsURL = "http://localhost:8790/"
	if c := post("/api/window"); c != http.StatusNoContent || got[0] != "instellingen" || got[2] != a.settingsURL || got[3] != "false" {
		t.Errorf("instellingen: %d %q", c, got)
	}
}

func TestAppTheme(t *testing.T) {
	a, config, _ := localApp(t)
	h := newServer(a.settingsRoutes()).Handler
	put := func(body string) int {
		r := httptest.NewRequest("PUT", "http://localhost:8790/api/theme", strings.NewReader(body))
		r.Header.Set("X-Dashboard", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := a.cfg.appTheme(); got != (AppTheme{Colors: defaultColors}) {
		t.Errorf("standaard: %+v", got)
	}
	own := AppTheme{"own", Colors{"#112233", "#445566", "#778899", "#000000"}}
	for _, mode := range []string{"own", "device", ""} { // de eigen kleuren blijven bewaard
		if c := put(`{"mode":"` + mode + `","colors":{"base":"#112233","sub":"#445566","text":"#778899","background":"#000000"}}`); c != http.StatusNoContent {
			t.Fatal(mode, c)
		}
		own.Mode = mode
		if cfg, err := loadConfig(config); err != nil || cfg.appTheme() != own {
			t.Errorf("%q: %+v %v", mode, cfg.appTheme(), err)
		}
	}
	for _, bad := range []string{"{", `{"mode":"x","colors":{"base":"#112233","sub":"#445566","text":"#778899","background":"#000000"}}`,
		`{"mode":"own"}`, `{"mode":"own","colors":{"base":"red;}","sub":"#445566","text":"#778899","background":"#000000"}}`} {
		if c := put(bad); c != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, c)
		}
	}
	if d, _ := a.cfg.get("abc"); d.colors() != defaultColors {
		t.Error("de kleuren van het toestel horen niet te veranderen")
	}
}

func TestLogo(t *testing.T) {
	a, _, _ := localApp(t)
	for path, h := range map[string]http.Handler{"/": a.settingsRoutes(), "/d/abc": a.displayRoutes()} {
		b := ask(newServer(h).Handler, "GET", "localhost:8790", path, "").Body.String()
		if strings.Contains(b, "LOGO_URI") || !strings.Contains(b, `rel="icon" href="data:image/svg+xml;base64,PHN2Zy`) {
			t.Errorf("%s heeft geen logo", path)
		}
	}
}

// Elke kopie van het programma moet de licenties bij zich hebben.
func TestLicenses(t *testing.T) {
	a, _, _ := localApp(t)
	got := ask(newServer(a.settingsRoutes()).Handler, "GET", "localhost:8790", "/api/licenses", "").Body.String()
	for _, want := range []string{"MIT License", "The Go Authors", "github.com/shirou/gopsutil", "Apache License"} {
		if !strings.Contains(got, want) {
			t.Errorf("de licenties missen %q", want)
		}
	}
}
