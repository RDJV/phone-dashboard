package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Item is een metric op een telefoonscherm. Naam en eenheid worden bewaard,
// zodat het scherm klopt als een sensor tijdelijk weg is.
type Item struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
	Big   bool   `json:"big"`
	Kind  string `json:"kind,omitempty"`
}

// Colors zijn de kleuren van een telefoonscherm, als #rrggbb.
type Colors struct {
	Base       string `json:"base"` // grote cijfers, balken en grafiek
	Sub        string `json:"sub"`  // namen van de metrics
	Text       string `json:"text"` // waarden in de lijst
	Background string `json:"background"`
}

var defaultColors = Colors{Base: "#5fe0b0", Sub: "#9fb0aa", Text: "#e8ecea", Background: "#000000"}

var reColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (c Colors) valid() bool {
	return reColor.MatchString(c.Base) && reColor.MatchString(c.Sub) && reColor.MatchString(c.Text) && reColor.MatchString(c.Background)
}

// colors geeft de gekozen kleuren, of de standaard als er niets (geldigs) is gekozen.
func (d DeviceConfig) colors() Colors {
	if d.Colors == nil || !d.Colors.valid() {
		return defaultColors
	}
	return *d.Colors
}

type DeviceConfig struct {
	Rotate    int     `json:"rotate,omitempty"` // seconden per pagina, 0 = zelf bladeren
	Graph     int     `json:"graph,omitempty"`  // minuten in de grafieken; zie graphSpans
	Colors    *Colors `json:"colors,omitempty"` // nil = standaardkleuren
	Serial    string  `json:"serial"`
	Name      string  `json:"name"`
	Enabled   bool    `json:"enabled"`
	Bluetooth string  `json:"bluetooth,omitempty"` // adres, of leeg = alleen USB
	Items     []Item  `json:"items"`               // nil = nog nooit ingesteld, gebruik standaardkeuze
}

type Config struct {
	mu      sync.Mutex
	path    string
	Lang    string                   `json:"lang,omitempty"` // een van langs, of leeg = nog niet bepaald
	Devices map[string]*DeviceConfig `json:"devices"`

	AppMode   string  `json:"appMode,omitempty"`   // kleuren van het instellingenscherm; zie appModes
	AppColors *Colors `json:"appColors,omitempty"` // de eigen kleuren, ook bewaard als ze nu niet gelden

	HideSensorTip bool `json:"hideSensorTip,omitempty"` // tip over LibreHardwareMonitor weggeklikt
	NoUpdateCheck bool `json:"noUpdateCheck,omitempty"` // niet elke dag op GitHub kijken
}

func loadConfig(path string) (*Config, error) {
	c := &Config{path: path, Devices: map[string]*DeviceConfig{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	if c.Lang == "" && len(c.Devices) > 0 {
		c.Lang = "nl" // van voor de vertaling
	}
	if c.Devices == nil {
		c.Devices = map[string]*DeviceConfig{}
	}
	return c, nil
}

func (c *Config) get(id string) (DeviceConfig, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.Devices[id]
	if d == nil {
		return DeviceConfig{}, false
	}
	return *d, true
}

func (c *Config) all() map[string]DeviceConfig {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]DeviceConfig, len(c.Devices))
	for k, v := range c.Devices {
		out[k] = *v
	}
	return out
}

func (c *Config) set(id string, d DeviceConfig) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Devices[id] = &d
	return c.save()
}

// linkBluetooth zet een Bluetooth-adres bij een toestel, en maakt dat zo nodig aan. Een adres hoort bij
// een toestel tegelijk.
func (c *Config) linkBluetooth(id, addr string, fresh DeviceConfig) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, d := range c.Devices {
		if addr != "" && d.Bluetooth == addr {
			d.Bluetooth = ""
		}
	}
	if c.Devices[id] == nil {
		c.Devices[id] = &fresh
	}
	c.Devices[id].Bluetooth = addr
	if addr != "" {
		c.Devices[id].Enabled = true
	}
	return c.save()
}

// uses meldt of er op een van de schermen een metric staat die zo begint.
func (c *Config) uses(prefix string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, d := range c.Devices {
		for _, it := range d.Items {
			if strings.HasPrefix(it.ID, prefix) {
				return true
			}
		}
	}
	return false
}

func (c *Config) lang() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Lang
}

func (c *Config) setLang(l string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Lang = l
	setLang(l)
	return c.save()
}

// appModes: "" volgt licht of donker van de computer, "device" het gekozen toestel, "own" eigen kleuren.
var appModes = []string{"", "device", "own"}

// AppTheme zijn de kleuren van het instellingenscherm.
type AppTheme struct {
	Mode   string `json:"mode"`
	Colors Colors `json:"colors"`
}

func (c *Config) appTheme() AppTheme {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := AppTheme{Colors: DeviceConfig{Colors: c.AppColors}.colors()}
	if slices.Contains(appModes, c.AppMode) {
		t.Mode = c.AppMode
	}
	return t
}

func (c *Config) setAppTheme(t AppTheme) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.AppMode, c.AppColors = t.Mode, nil
	if t.Colors != defaultColors {
		c.AppColors = &t.Colors
	}
	return c.save()
}

func (c *Config) sensorTipHidden() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.HideSensorTip
}

func (c *Config) updateCheck() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.NoUpdateCheck
}

func (c *Config) setUpdateCheck(on bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.NoUpdateCheck = !on
	return c.save()
}

func (c *Config) hideSensorTip() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.HideSensorTip = true
	return c.save()
}

func (c *Config) remove(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.Devices, id)
	return c.save()
}

func (c *Config) save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
