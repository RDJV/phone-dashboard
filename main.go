// Phone Dashboard: toont pc-metrics op Android-telefoons die via USB zijn aangesloten.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed VERSION
var versionFile string

var version = strings.TrimSpace(versionFile)

//go:embed LICENSE
var license string

//go:embed THIRD-PARTY-LICENSES.txt
var thirdParty string

// licenses hoort bij elke kopie van het programma, dus zit het erin.
func licenses() string { return license + "\n" + strings.Repeat("=", 78) + "\n\n" + thirdParty }

// androidApp is de app voor Bluetooth, als die bij het bouwen klaarstond.
//
//go:embed all:android/apk
var androidFS embed.FS

func androidApp() []byte {
	b, _ := androidFS.ReadFile("android/apk/phone-dashboard.apk")
	return b
}

//go:embed web
var webFS embed.FS

const (
	firstDisplayPort  = 8765 // wordt via adb doorgegeven aan de telefoon
	firstSettingsPort = 8790 // alleen bereikbaar op deze computer
	portTries         = 9
)

func main() { onMainThread(run) }

func run() {
	var after func()
	defer func() { // als laatste, dus als de poorten vrij zijn
		if after != nil {
			after()
		}
	}()
	if len(os.Args) > 1 && runCLI(os.Args[1], os.Args[2:]) {
		return
	}
	noWindow := flag.Bool("no-window", false, "start zonder het instellingenscherm te openen")
	noSettings := flag.Bool("no-settings", false, "start zonder instellingenscherm; poort 8790 blijft dicht")
	cfgPath := flag.String("config", "", "pad naar config.json")
	showVersion := flag.Bool("version", false, "toon versie")
	showLicenses := flag.Bool("licenses", false, "toon de licenties")
	updateFailed := flag.Bool(updateFailedFlag, false, "alleen voor intern gebruik")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if *showLicenses {
		fmt.Print(licenses())
		return
	}
	var settings net.Listener
	var sport int
	if !*noSettings {
		var running string
		settings, sport, running = listenSettings()
		if running != "" { // er draait er al een: alleen het venster openen
			if !*noWindow {
				showRunning(running)
			}
			return
		}
	}
	// Pas hier, zodat een map met de oude naam niet verhuist terwijl een ander exemplaar hem gebruikt.
	if *cfgPath == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		*cfgPath = filepath.Join(appDir(dir), "config.json")
	}
	if err := os.MkdirAll(filepath.Dir(*cfgPath), 0o755); err != nil {
		log.Fatal(err)
	}
	// Op Windows is er geen console, dus alles gaat ook naar een logbestand. Pas hier, zodat een
	// tweede start niet in het logbestand van het lopende exemplaar komt.
	if f, err := openLog(filepath.Dir(*cfgPath)); err == nil {
		if hasConsole {
			log.SetOutput(io.MultiWriter(os.Stderr, f))
		} else {
			log.SetOutput(f)
		}
	}
	if settings == nil && !*noSettings {
		log.Fatal("geen vrije poort voor het instellingenscherm")
	}
	display, dport := listenRange(firstDisplayPort)
	if display == nil {
		log.Fatal("geen vrije poort voor het telefoonscherm")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config.json is niet leesbaar (%v); herstel of verwijder %s", err, *cfgPath)
	}
	if cfg.Lang != "" {
		setLang(cfg.Lang)
	} else {
		setLang(envLang())
	}
	app := &App{cfg: cfg, sampler: newSampler(), hook: newClaudeHook(claudeRoot()), phones: newPhones(cfg, dport), opener: &opener{folder: focusFolder, url: openURL}, displayPort: dport, quit: stop, show: newWindows(filepath.Dir(*cfgPath))}

	routes := app.displayRoutes()
	app.bt = newBluetooth(cfg, systemRadio(), routes, app.phones.ready)
	app.adb = &adbInstaller{url: adbURL, sum: adbSum, dir: ownADBDir(), done: func() {
		tools.forget("adb")
		app.phones.refresh()
	}}
	app.update = newUpdater(cfg.updateCheck, stop)
	if *updateFailed {
		app.update.err = tr("de nieuwe versie startte niet, dus de vorige is terug", "the new version did not start, so the previous one is back")
	}
	after = func() { app.update.finish(os.Args[1:]) }
	app.sampler.graphs = cfg.graphs
	app.sampler.usage.wanted = func() bool { return cfg.uses("claude.limit") }

	if err := app.hook.repair(); err != nil {
		log.Printf("melding van Claude Code bijwerken: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); app.sampler.run(ctx) }()
	go func() { defer wg.Done(); app.phones.run(ctx) }()
	go func() { defer wg.Done(); app.bt.run(ctx) }()

	ds := newServer(routes)
	defer ds.Close()
	go ds.Serve(display)

	if settings != nil {
		ss := newServer(app.settingsRoutes())
		defer ss.Close()
		go ss.Serve(settings)
		go app.update.run(ctx)
		app.settingsURL = fmt.Sprintf("http://localhost:%d/", sport)
		log.Printf(programName+" %s; instellingen op %s, telefoonscherm op poort %d", version, app.settingsURL, dport)
		if !*noWindow {
			app.openSettings()
		}
	} else {
		log.Printf(programName+" %s; zonder instellingenscherm, telefoonscherm op poort %d", version, dport)
	}
	<-ctx.Done()
	wg.Wait() // ruimt de koppelingen op
}

// showRunning vraagt het exemplaar dat al draait om zijn venster. Een oudere versie kent die vraag
// niet; dan opent de browser het scherm.
func showRunning(url string) {
	allowForeground()
	c := http.Client{Timeout: 25 * time.Second}
	if r, err := http.NewRequest("POST", url+"api/window", nil); err == nil {
		r.Header.Set("X-Dashboard", "1")
		if a, err := c.Do(r); err == nil {
			a.Body.Close()
			if a.StatusCode == http.StatusNoContent {
				return
			}
		}
	}
	openWindow(url)
}

// newServer is de enige manier om een webserver te maken, zodat de hostcontrole er altijd op zit.
func newServer(h http.Handler) *http.Server {
	return &http.Server{Handler: localOnly(h), ReadHeaderTimeout: 5 * time.Second}
}

// listenLocal luistert alleen op deze computer; andere computers in het netwerk kunnen er niet bij.
func listenLocal(port int) (net.Listener, error) {
	return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
}

func listenRange(first int) (net.Listener, int) {
	for p := first; p < first+portTries; p++ {
		if l, err := listenLocal(p); err == nil {
			return l, p
		}
	}
	return nil, 0
}

// listenSettings geeft een listener, of de URL van een exemplaar dat al draait.
func listenSettings() (net.Listener, int, string) {
	c := http.Client{Timeout: time.Second}
	for p := firstSettingsPort; p < firstSettingsPort+portTries; p++ {
		l, err := listenLocal(p)
		if err == nil {
			return l, p, ""
		}
		url := fmt.Sprintf("http://localhost:%d/", p)
		if r, err := c.Get(url + "api/ping"); err == nil {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 100))
			r.Body.Close()
			if isOurs(string(b)) {
				return nil, 0, url
			}
		}
	}
	return nil, 0, ""
}
