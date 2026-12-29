package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

type App struct {
	cfg         *Config
	sampler     *Sampler
	phones      *Phones
	bt          *Bluetooth
	adb         *adbInstaller
	update      *updater
	opener      *opener
	hook        *claudeHook
	displayPort int
	settingsURL string
	quit        func()
	show        showFunc // nil if this system has no windows of our own
}

// showFunc opens a window of our own, or brings it to the front if it is already open.
type showFunc func(windowSpec) error

type windowSpec struct {
	Key   string // one window at a time per key; another URL replaces it with a new one
	State string // name under which it remembers its place
	Title string
	URL   string
	Pane  bool // small window without a title bar
	W, H  int  // size for the first time
}

func (a *App) openSettings() {
	if a.show != nil {
		err := a.show(windowSpec{Key: "settings", State: "settings", Title: appTitle, URL: a.settingsURL, W: 1180, H: 800})
		if err == nil {
			return
		}
		log.Print(err)
	}
	openWindow(a.settingsURL)
}

// localOnly refuses requests with a foreign host name (DNS rebinding).
func localOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "localhost" && host != "127.0.0.1") {
			http.Error(w, "local only", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

func page(name string) http.HandlerFunc {
	b, err := fs.ReadFile(webFS, "web/"+name)
	if err != nil {
		panic(err)
	}
	b = withLogo(withTexts(b))
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	}
}

//go:embed logo/logo.svg
var logo []byte

// withLogo puts the logo in the page itself, so that it needs no extra address.
func withLogo(page []byte) []byte {
	uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(logo)
	return bytes.ReplaceAll(page, []byte("LOGO_URI"), []byte(uri))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func (a *App) items(id string, ms []Metric) []Item {
	if c, ok := a.cfg.get(id); ok && c.Items != nil {
		return c.Items
	}
	return defaultItems(ms)
}

// displayRoutes is all the phone can reach. Everything is read-only, except
// opening a line from a list on the computer and hiding lines of the list of sessions.
func (a *App) displayRoutes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /d/{id}", page("display.html"))
	m.HandleFunc("POST /open/{session}", a.write(a.openSession))
	m.HandleFunc("POST /hide/{line}", a.write(a.hideLine))
	m.HandleFunc("POST /show", a.write(a.showHidden))
	m.HandleFunc("GET /stats/{id}", func(w http.ResponseWriter, r *http.Request) {
		type tile struct {
			Metric
			Big   bool   `json:"big"`
			Graph *Graph `json:"g,omitempty"`
		}
		ms := a.sampler.snapshot()
		by := map[string]Metric{}
		for _, x := range ms {
			by[x.ID] = x
		}
		tiles := []tile{}
		c, _ := a.cfg.get(r.PathValue("id"))
		for _, it := range a.items(r.PathValue("id"), ms) {
			x, ok := by[it.ID]
			if !ok {
				x = Metric{ID: it.ID, Label: it.Label, Unit: it.Unit, Kind: it.Kind}
			}
			t := tile{Metric: x, Big: it.Big}
			if it.Big && c.Graph > 0 {
				t.Graph = a.sampler.history.graph(time.Now(), it.ID, c.Graph)
			}
			tiles = append(tiles, t)
		}
		writeJSON(w, map[string]any{"tiles": tiles, "colors": c.colors(), "rotate": c.Rotate, "lang": curLang()})
	})
	// Only the preview in the settings page may put this screen in a frame.
	return frameAncestors("http://localhost:* http://127.0.0.1:*", m)
}

type deviceView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Model     string `json:"model"`
	Serial    string `json:"serial"`
	State     string `json:"state"` // device, unauthorized, offline, away
	Enabled   bool   `json:"enabled"`
	Open      bool   `json:"open"`
	Error     string `json:"error,omitempty"`
	Items     []Item `json:"items"`
	Colors    Colors `json:"colors"`
	Rotate    int    `json:"rotate"`
	Graph     int    `json:"graph"`
	Bluetooth string `json:"bluetooth"` // address, or empty
	Wireless  bool   `json:"wireless"`  // connected over Bluetooth now
	Added     bool   `json:"added"`     // added by hand; the cable never finds it
	AppOld    bool   `json:"appOld"`    // the Android app on it is older than the one in this program
}

func (a *App) devices(ms []Metric) []deviceView {
	list, errs, open := a.phones.status()
	out := []deviceView{}
	seen := map[string]bool{}
	for _, p := range list {
		c, _ := a.cfg.get(p.ID)
		seen[p.ID] = true
		name := c.Name
		if name == "" {
			name = p.Model
		}
		if name == "" {
			name = tr("Phone")
		}
		out = append(out, deviceView{p.ID, name, p.Model, p.Serial, p.State, c.Enabled, open[p.ID], errs[p.ID], a.items(p.ID, ms), c.colors(), c.Rotate, c.Graph, c.Bluetooth, false, false, false})
	}
	for id, c := range a.cfg.all() {
		if !seen[id] {
			out = append(out, deviceView{ID: id, Name: c.Name, Serial: c.Serial, State: "away", Enabled: c.Enabled, Items: a.items(id, ms), Colors: c.colors(), Rotate: c.Rotate, Graph: c.Graph, Bluetooth: c.Bluetooth, Added: strings.HasPrefix(c.Serial, addedSerial)})
		}
	}
	for i := range out {
		on, err := a.bt.status(out[i].ID)
		out[i].Wireless = on
		app := a.phones.app(out[i].ID)
		if on {
			app = a.bt.app(out[i].ID)
		}
		out[i].AppOld = app != "" && newer(version, app) && androidApp() != nil
		if out[i].Error == "" {
			out[i].Error = err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name+out[i].ID < out[j].Name+out[j].ID })
	return out
}

func (a *App) settingsRoutes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", page("settings.html"))
	m.HandleFunc("GET /api/ping", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(programName + " " + version)) })
	m.HandleFunc("GET /api/licenses", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, licenses())
	})
	m.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		ms := a.sampler.snapshot()
		host, _ := os.Hostname()
		canInstall, installing, installErr := a.adb.status()
		_, hook := a.hook.on()
		writeJSON(w, map[string]any{
			"version": version, "host": host, "os": runtime.GOOS, "displayPort": a.displayPort, "bluetooth": a.bt.radio != nil, "canPair": a.bt.canPair(), "pairing": a.bt.pairing(), "apk": androidApp() != nil, "panes": a.show != nil,
			"adb": tools.find("adb") != "", "adbHint": adbHint, "defaultColors": defaultColors, "app": a.cfg.appTheme(), "lang": curLang(), "langSet": a.cfg.lang() != "", "claude": a.sampler.claude.status(), "claudeDir": a.sampler.claude.root, "claudeHook": hook, "claudeSettings": a.hook.file, "pulls": a.sampler.pullChoices(),
			"update": a.update.status(), "adbInstall": canInstall, "adbBusy": installing, "adbError": installErr,
			"sensorTip": useLHM && !a.sampler.lhm.ok() && !a.cfg.sensorTipHidden(), "metrics": ms, "devices": a.devices(ms),
		})
	})
	m.HandleFunc("POST /api/device", a.write(a.addPhone))
	m.HandleFunc("POST /api/device/{id}/code", a.write(a.showCode))
	m.HandleFunc("DELETE /api/device/{id}/code", a.write(a.hideCode))
	m.HandleFunc("PUT /api/device/{id}", a.write(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var in struct {
			Name    string  `json:"name"`
			Enabled bool    `json:"enabled"`
			Items   []Item  `json:"items"`
			Colors  *Colors `json:"colors"`
			Rotate  int     `json:"rotate"`
			Graph   int     `json:"graph"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&in); err != nil {
			http.Error(w, tr("invalid data"), http.StatusBadRequest)
			return
		}
		if in.Colors != nil && !in.Colors.valid() {
			http.Error(w, tr("invalid colour"), http.StatusBadRequest)
			return
		}
		if !slices.Contains(graphSpans, in.Graph) {
			http.Error(w, tr("invalid data"), http.StatusBadRequest)
			return
		}
		if in.Colors != nil && *in.Colors == defaultColors {
			in.Colors = nil
		}
		serial := ""
		for _, d := range a.devices(nil) {
			if d.ID == id {
				serial = d.Serial
			}
		}
		if serial == "" {
			http.Error(w, tr("unknown phone"), http.StatusNotFound)
			return
		}
		if in.Items == nil {
			in.Items = []Item{}
		}
		old, _ := a.cfg.get(id)
		if err := a.cfg.set(id, DeviceConfig{Bluetooth: old.Bluetooth, Serial: serial, Name: in.Name, Enabled: in.Enabled, Items: in.Items, Colors: in.Colors, Rotate: min(max(in.Rotate, 0), 600), Graph: in.Graph}); err != nil {
			http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		a.phones.refresh()
		a.bt.refresh()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("GET /api/bluetooth", func(w http.ResponseWriter, _ *http.Request) {
		ds, err := a.bt.paired()
		if err != nil {
			log.Print(err)
		}
		writeJSON(w, map[string]any{"supported": a.bt.radio != nil, "devices": ds, "advice": btAdvice(err)})
	})
	m.HandleFunc("POST /api/bluetooth/settings", a.write(func(w http.ResponseWriter, _ *http.Request) {
		if a.bt.radio == nil {
			http.Error(w, "no Bluetooth", http.StatusNotImplemented)
			return
		}
		if err := a.opener.url(a.bt.radio.setup); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/device/{id}/app", a.write(func(w http.ResponseWriter, r *http.Request) {
		apk := androidApp()
		if apk == nil {
			http.Error(w, "this build does not include the app", http.StatusNotImplemented)
			return
		}
		if err := a.phones.installApp(r.Context(), r.PathValue("id"), apk); errors.Is(err, errNoCable) {
			http.Error(w, tr("unknown phone"), http.StatusNotFound)
			return
		} else if err != nil {
			log.Printf("installing the app: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	// Without an id a new device is added; with an id Bluetooth shares the settings of that device.
	m.HandleFunc("POST /api/bluetooth", a.write(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Addr, ID string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			http.Error(w, tr("invalid data"), http.StatusBadRequest)
			return
		}
		ds, _ := a.bt.paired()
		i := slices.IndexFunc(ds, func(d btDevice) bool { return d.Addr == in.Addr })
		known := in.ID == "" || slices.ContainsFunc(a.devices(nil), func(d deviceView) bool { return d.ID == in.ID })
		if i < 0 || !known {
			http.Error(w, tr("unknown phone"), http.StatusNotFound)
			return
		}
		fresh := DeviceConfig{Serial: in.Addr, Name: ds[i].Name, Enabled: true}
		if in.ID == "" {
			in.ID = phoneID(in.Addr)
		} else {
			for _, d := range a.devices(nil) { // connected, but never set up
				if d.ID == in.ID {
					fresh = DeviceConfig{Serial: d.Serial, Name: d.Name}
				}
			}
		}
		if err := a.cfg.linkBluetooth(in.ID, in.Addr, fresh); err != nil {
			http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		a.bt.refresh()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("DELETE /api/device/{id}/bluetooth", a.write(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, ok := a.cfg.get(id); !ok {
			http.Error(w, tr("unknown phone"), http.StatusNotFound)
			return
		}
		if err := a.cfg.linkBluetooth(id, "", DeviceConfig{}); err != nil {
			http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		a.bt.refresh()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("PUT /api/lang/{lang}", a.write(func(w http.ResponseWriter, r *http.Request) {
		l := r.PathValue("lang")
		if !validLang(l) {
			http.Error(w, strings.Join(langs, " / "), http.StatusBadRequest)
			return
		}
		if err := a.cfg.setLang(l); err != nil {
			http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		a.sampler.remeasure()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("PUT /api/pull/{forge}", a.write(a.choosePull))
	m.HandleFunc("PUT /api/theme", a.write(func(w http.ResponseWriter, r *http.Request) {
		var in AppTheme
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil || !slices.Contains(appModes, in.Mode) {
			http.Error(w, tr("invalid data"), http.StatusBadRequest)
			return
		}
		if !in.Colors.valid() {
			http.Error(w, tr("invalid colour"), http.StatusBadRequest)
			return
		}
		if err := a.cfg.setAppTheme(in); err != nil {
			http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("DELETE /api/device/{id}", a.write(func(w http.ResponseWriter, r *http.Request) {
		if err := a.cfg.remove(r.PathValue("id")); err != nil {
			http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/device/{id}/open", a.write(func(w http.ResponseWriter, r *http.Request) {
		a.phones.reopen(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	}))
	// The dashboard of a device on the screen of the computer itself, in the shape of the preview.
	m.HandleFunc("POST /api/device/{id}/pane", a.write(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		all := a.devices(nil)
		i := slices.IndexFunc(all, func(d deviceView) bool { return d.ID == id })
		if i < 0 {
			http.Error(w, tr("unknown phone"), http.StatusNotFound)
			return
		}
		if a.show == nil {
			http.Error(w, "no windows of our own", http.StatusNotImplemented)
			return
		}
		v := windowSpec{Key: "screen-" + id, State: "screen-" + id, Title: appTitle + " – " + all[i].Name, Pane: true, W: 480, H: 300}
		form := "phone"
		if r.URL.Query().Get("shape") == "tablet" {
			form, v.W, v.H = "tablet", 800, 500
			v.State += "-tablet"
		}
		v.URL = fmt.Sprintf("http://localhost:%d/d/%s?window=%s", a.displayPort, id, form)
		if r.URL.Query().Get("portrait") == "1" {
			v.W, v.H = v.H, v.W
			v.State += "-portrait"
			v.URL += "&portrait"
		}
		if err := a.show(v); err != nil {
			log.Print(err)
			http.Error(w, "could not open the window", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/window", a.write(func(w http.ResponseWriter, _ *http.Request) {
		a.openSettings()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/adb/install", a.write(func(w http.ResponseWriter, _ *http.Request) {
		a.adb.start()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/update", a.write(func(w http.ResponseWriter, _ *http.Request) {
		a.update.start()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/update/check", a.write(func(w http.ResponseWriter, _ *http.Request) {
		a.update.look()
		w.WriteHeader(http.StatusNoContent)
	}))
	setAuto := func(on bool) http.HandlerFunc {
		return a.write(func(w http.ResponseWriter, _ *http.Request) {
			if err := a.cfg.setUpdateCheck(on); err != nil {
				http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
				return
			}
			if on {
				select {
				case a.update.kick <- struct{}{}:
				default:
				}
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	m.HandleFunc("PUT /api/update/auto", setAuto(true))
	m.HandleFunc("DELETE /api/update/auto", setAuto(false))
	setHook := func(on bool) http.HandlerFunc {
		return a.write(func(w http.ResponseWriter, _ *http.Request) {
			if err := a.hook.set(on); err != nil {
				log.Printf("settings of Claude Code: %v", err)
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	m.HandleFunc("POST /api/claude/hook", setHook(true))
	m.HandleFunc("DELETE /api/claude/hook", setHook(false))
	m.HandleFunc("DELETE /api/tip/sensors", a.write(func(w http.ResponseWriter, _ *http.Request) {
		if err := a.cfg.hideSensorTip(); err != nil {
			http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/quit", a.write(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		http.NewResponseController(w).Flush() // the answer must be sent before the server closes
		a.quit()
	}))
	return frameAncestors("'none'", m)
}

// frameAncestors keeps a website from putting the page in an invisible frame and making you click.
func frameAncestors(from string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors "+from)
		h.ServeHTTP(w, r)
	})
}

// write requires a header of our own; another website cannot send it.
func (a *App) write(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Dashboard") != "1" {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}
