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
	show        showFunc // nil als dit systeem geen eigen vensters heeft
}

// showFunc opent een eigen venster, of haalt het naar voren als het al open is.
type showFunc func(windowSpec) error

type windowSpec struct {
	Key   string // per sleutel is er een venster tegelijk; met een andere URL komt er een nieuw voor in de plaats
	State string // naam waaronder het zijn plaats onthoudt
	Title string
	URL   string
	Pane  bool // klein venster zonder titelbalk
	W, H  int  // maat voor de eerste keer
}

func (a *App) openSettings() {
	if a.show != nil {
		err := a.show(windowSpec{Key: "instellingen", State: "instellingen", Title: appTitle, URL: a.settingsURL, W: 1180, H: 800})
		if err == nil {
			return
		}
		log.Print(err)
	}
	openWindow(a.settingsURL)
}

// localOnly weigert verzoeken met een vreemde hostnaam (DNS-rebinding).
func localOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "localhost" && host != "127.0.0.1") {
			http.Error(w, "alleen lokaal", http.StatusForbidden)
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

// withLogo zet het logo in de pagina zelf, zodat er geen extra adres voor nodig is.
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

// displayRoutes is het enige dat de telefoon kan bereiken. Alles is alleen lezen, behalve
// het openen van een sessie uit de lijst.
func (a *App) displayRoutes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /d/{id}", page("display.html"))
	m.HandleFunc("POST /open/{session}", a.write(a.openSession))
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
	// Alleen het voorbeeld in het instellingenscherm mag dit scherm in een frame zetten.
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
	Bluetooth string `json:"bluetooth"` // adres, of leeg
	Wireless  bool   `json:"wireless"`  // nu via Bluetooth verbonden
	AppOld    bool   `json:"appOld"`    // de Android-app erop is ouder dan die in dit programma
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
			name = tr("Telefoon", "Phone")
		}
		out = append(out, deviceView{p.ID, name, p.Model, p.Serial, p.State, c.Enabled, open[p.ID], errs[p.ID], a.items(p.ID, ms), c.colors(), c.Rotate, c.Graph, c.Bluetooth, false, false})
	}
	for id, c := range a.cfg.all() {
		if !seen[id] {
			out = append(out, deviceView{ID: id, Name: c.Name, Serial: c.Serial, State: "away", Enabled: c.Enabled, Items: a.items(id, ms), Colors: c.colors(), Rotate: c.Rotate, Graph: c.Graph, Bluetooth: c.Bluetooth})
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
			"version": version, "host": host, "os": runtime.GOOS, "displayPort": a.displayPort, "bluetooth": a.bt.radio != nil, "apk": androidApp() != nil, "panes": a.show != nil,
			"adb": tools.find("adb") != "", "adbHint": adbHint, "defaultColors": defaultColors, "app": a.cfg.appTheme(), "lang": curLang(), "langSet": a.cfg.lang() != "", "claude": a.sampler.claude.status(), "claudeDir": a.sampler.claude.root, "claudeHook": hook, "claudeSettings": a.hook.file,
			"update": a.update.status(), "adbInstall": canInstall, "adbBusy": installing, "adbError": installErr,
			"sensorTip": useLHM && !a.sampler.lhm.ok() && !a.cfg.sensorTipHidden(), "metrics": ms, "devices": a.devices(ms),
		})
	})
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
			http.Error(w, tr("ongeldige gegevens", "invalid data"), http.StatusBadRequest)
			return
		}
		if in.Colors != nil && !in.Colors.valid() {
			http.Error(w, tr("ongeldige kleur", "invalid colour"), http.StatusBadRequest)
			return
		}
		if !slices.Contains(graphSpans, in.Graph) {
			http.Error(w, tr("ongeldige gegevens", "invalid data"), http.StatusBadRequest)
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
			http.Error(w, tr("onbekende telefoon", "unknown phone"), http.StatusNotFound)
			return
		}
		if in.Items == nil {
			in.Items = []Item{}
		}
		old, _ := a.cfg.get(id)
		if err := a.cfg.set(id, DeviceConfig{Bluetooth: old.Bluetooth, Serial: serial, Name: in.Name, Enabled: in.Enabled, Items: in.Items, Colors: in.Colors, Rotate: min(max(in.Rotate, 0), 600), Graph: in.Graph}); err != nil {
			http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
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
			http.Error(w, "geen Bluetooth", http.StatusNotImplemented)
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
			http.Error(w, "deze build bevat de app niet", http.StatusNotImplemented)
			return
		}
		if err := a.phones.installApp(r.Context(), r.PathValue("id"), apk); errors.Is(err, errNoCable) {
			http.Error(w, tr("onbekende telefoon", "unknown phone"), http.StatusNotFound)
			return
		} else if err != nil {
			log.Printf("app installeren: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	// Zonder id komt er een nieuw toestel bij; met id deelt Bluetooth de instellingen van dat toestel.
	m.HandleFunc("POST /api/bluetooth", a.write(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Addr, ID string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			http.Error(w, tr("ongeldige gegevens", "invalid data"), http.StatusBadRequest)
			return
		}
		ds, _ := a.bt.paired()
		i := slices.IndexFunc(ds, func(d btDevice) bool { return d.Addr == in.Addr })
		known := in.ID == "" || slices.ContainsFunc(a.devices(nil), func(d deviceView) bool { return d.ID == in.ID })
		if i < 0 || !known {
			http.Error(w, tr("onbekende telefoon", "unknown phone"), http.StatusNotFound)
			return
		}
		fresh := DeviceConfig{Serial: in.Addr, Name: ds[i].Name, Enabled: true}
		if in.ID == "" {
			in.ID = phoneID(in.Addr)
		} else {
			for _, d := range a.devices(nil) { // aangesloten, maar nog nooit ingesteld
				if d.ID == in.ID {
					fresh = DeviceConfig{Serial: d.Serial, Name: d.Name}
				}
			}
		}
		if err := a.cfg.linkBluetooth(in.ID, in.Addr, fresh); err != nil {
			http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		a.bt.refresh()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("DELETE /api/device/{id}/bluetooth", a.write(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, ok := a.cfg.get(id); !ok {
			http.Error(w, tr("onbekende telefoon", "unknown phone"), http.StatusNotFound)
			return
		}
		if err := a.cfg.linkBluetooth(id, "", DeviceConfig{}); err != nil {
			http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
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
			http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		a.sampler.remeasure()
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("PUT /api/theme", a.write(func(w http.ResponseWriter, r *http.Request) {
		var in AppTheme
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil || !slices.Contains(appModes, in.Mode) {
			http.Error(w, tr("ongeldige gegevens", "invalid data"), http.StatusBadRequest)
			return
		}
		if !in.Colors.valid() {
			http.Error(w, tr("ongeldige kleur", "invalid colour"), http.StatusBadRequest)
			return
		}
		if err := a.cfg.setAppTheme(in); err != nil {
			http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("DELETE /api/device/{id}", a.write(func(w http.ResponseWriter, r *http.Request) {
		if err := a.cfg.remove(r.PathValue("id")); err != nil {
			http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/device/{id}/open", a.write(func(w http.ResponseWriter, r *http.Request) {
		a.phones.reopen(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	}))
	// Het dashboard van een toestel op het scherm van de computer zelf, in de vorm van het voorbeeld.
	m.HandleFunc("POST /api/device/{id}/pane", a.write(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		all := a.devices(nil)
		i := slices.IndexFunc(all, func(d deviceView) bool { return d.ID == id })
		if i < 0 {
			http.Error(w, tr("onbekende telefoon", "unknown phone"), http.StatusNotFound)
			return
		}
		if a.show == nil {
			http.Error(w, "geen eigen vensters", http.StatusNotImplemented)
			return
		}
		v := windowSpec{Key: "scherm-" + id, State: "scherm-" + id, Title: appTitle + " – " + all[i].Name, Pane: true, W: 480, H: 300}
		form := "telefoon"
		if r.URL.Query().Get("vorm") == "tablet" {
			form, v.W, v.H = "tablet", 800, 500
			v.State += "-tablet"
		}
		v.URL = fmt.Sprintf("http://localhost:%d/d/%s?venster=%s", a.displayPort, id, form)
		if r.URL.Query().Get("staand") == "1" {
			v.W, v.H = v.H, v.W
			v.State += "-staand"
			v.URL += "&staand"
		}
		if err := a.show(v); err != nil {
			log.Print(err)
			http.Error(w, "venster openen mislukt", http.StatusInternalServerError)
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
				http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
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
				log.Printf("instellingen van Claude Code: %v", err)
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
			http.Error(w, tr("opslaan mislukt: ", "saving failed: ")+err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	m.HandleFunc("POST /api/quit", a.write(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		http.NewResponseController(w).Flush() // het antwoord moet weg zijn voor de server sluit
		a.quit()
	}))
	return frameAncestors("'none'", m)
}

// frameAncestors voorkomt dat een website het scherm onzichtbaar in een frame zet en je laat klikken.
func frameAncestors(from string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors "+from)
		h.ServeHTTP(w, r)
	})
}

// write eist een eigen header; een andere website kan die niet meesturen.
func (a *App) write(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Dashboard") != "1" {
			http.Error(w, "geweigerd", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}
