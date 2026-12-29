// Phone Dashboard: shows PC metrics on Android phones that are connected over USB.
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

// licenses belongs with every copy of the program, so it is built in.
func licenses() string { return license + "\n" + strings.Repeat("=", 78) + "\n\n" + thirdParty }

// androidApp is the app for Bluetooth, if it was ready when this was built.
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
	firstDisplayPort  = 8765 // passed on to the phone through adb
	firstSettingsPort = 8790 // only reachable on this computer
	portTries         = 9
)

func main() { onMainThread(run) }

func run() {
	var after func()
	defer func() { // last, so once the ports are free
		if after != nil {
			after()
		}
	}()
	if len(os.Args) > 1 && runCLI(os.Args[1], os.Args[2:]) {
		return
	}
	noWindow := flag.Bool("no-window", false, "start without opening the settings window")
	noSettings := flag.Bool("no-settings", false, "start without the settings page; port 8790 stays closed")
	cfgPath := flag.String("config", "", "path to config.json")
	showVersion := flag.Bool("version", false, "show the version")
	showLicenses := flag.Bool("licenses", false, "show the licences")
	updateFailed := flag.Bool(updateFailedFlag, false, "for internal use only")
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
		if running != "" { // one is already running: only open the window
			if !*noWindow {
				showRunning(running)
			}
			return
		}
	}
	// Only here, so that a folder with the old name does not move while another copy is using it.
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
	// Windows has no console, so everything also goes to a log file. Only here, so that a second start
	// does not write to the log file of the running copy.
	if f, err := openLog(filepath.Dir(*cfgPath)); err == nil {
		if hasConsole {
			log.SetOutput(io.MultiWriter(os.Stderr, f))
		} else {
			log.SetOutput(f)
		}
	}
	if settings == nil && !*noSettings {
		log.Fatal("no free port for the settings page")
	}
	display, dport := listenRange(firstDisplayPort)
	if display == nil {
		log.Fatal("no free port for the phone screen")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("cannot read config.json (%v); repair or delete %s", err, *cfgPath)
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
		app.update.err = tr("the new version did not start, so the previous one is back")
	}
	after = func() { app.update.finish(os.Args[1:]) }
	app.sampler.graphs = cfg.graphs
	app.sampler.usage.wanted = func() bool { return cfg.uses("claude.limit") }
	if settings != nil { // the service on a server runs as a user of its own, which is not signed in to GitHub
		app.sampler.github = &prClient{wanted: func() bool { return cfg.uses("github.") }, chosen: cfg.pull, fetch: fetchPulls}
	}

	if err := app.hook.repair(); err != nil {
		log.Printf("updating the Claude Code hook: %v", err)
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
		log.Printf(programName+" %s; settings at %s, phone screen on port %d", version, app.settingsURL, dport)
		if !*noWindow {
			app.openSettings()
		}
	} else {
		log.Printf(programName+" %s; without the settings page, phone screen on port %d", version, dport)
	}
	<-ctx.Done()
	wg.Wait() // removes the port forwards
}

// showRunning asks the copy that is already running for its window. An older version does not know that
// request; the browser then opens the page.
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

// newServer is the only way to make a web server, so that the host check is always in place.
func newServer(h http.Handler) *http.Server {
	return &http.Server{Handler: localOnly(h), ReadHeaderTimeout: 5 * time.Second}
}

// listenLocal listens on this computer only; other computers on the network cannot reach it.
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

// listenSettings returns a listener, or the URL of a copy that is already running.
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
