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

// Item is a metric on a phone screen. The name and unit are saved,
// so that the screen is right when a sensor is gone for a while.
type Item struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
	Big   bool   `json:"big"`
	Kind  string `json:"kind,omitempty"`
}

// Colors are the colours of a phone screen, as #rrggbb.
type Colors struct {
	Base       string `json:"base"` // large numbers, bars and chart
	Sub        string `json:"sub"`  // names of the metrics
	Text       string `json:"text"` // values in the list
	Background string `json:"background"`
}

var defaultColors = Colors{Base: "#5fe0b0", Sub: "#9fb0aa", Text: "#e8ecea", Background: "#000000"}

var reColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (c Colors) valid() bool {
	return reColor.MatchString(c.Base) && reColor.MatchString(c.Sub) && reColor.MatchString(c.Text) && reColor.MatchString(c.Background)
}

// colors returns the chosen colours, or the default if nothing (valid) was chosen.
func (d DeviceConfig) colors() Colors {
	if d.Colors == nil || !d.Colors.valid() {
		return defaultColors
	}
	return *d.Colors
}

type DeviceConfig struct {
	Rotate    int     `json:"rotate,omitempty"` // seconds per page, 0 = swipe by hand
	Graph     int     `json:"graph,omitempty"`  // minutes in the charts; see graphSpans
	Colors    *Colors `json:"colors,omitempty"` // nil = default colours
	Serial    string  `json:"serial"`
	Name      string  `json:"name"`
	Enabled   bool    `json:"enabled"`
	Bluetooth string  `json:"bluetooth,omitempty"` // address, or empty = USB only
	Items     []Item  `json:"items"`               // nil = never set up, use the default choice
}

type Config struct {
	mu      sync.Mutex
	path    string
	Lang    string                   `json:"lang,omitempty"` // one of langs, or empty = not decided yet
	Devices map[string]*DeviceConfig `json:"devices"`

	AppMode   string  `json:"appMode,omitempty"`   // colours of the settings page; see appModes
	AppColors *Colors `json:"appColors,omitempty"` // the user's own colours, also kept while they are not in use

	HideSensorTip bool `json:"hideSensorTip,omitempty"` // tip about LibreHardwareMonitor dismissed
	NoUpdateCheck bool `json:"noUpdateCheck,omitempty"` // do not look on GitHub every day

	// Pull request whose checks to show; empty = the one that changed last.
	Pull  string `json:"pull,omitempty"`  // on GitHub, as owner/repo#12
	Merge string `json:"merge,omitempty"` // on GitLab, as group/project!12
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
		c.Lang = "nl" // from before the translations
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

// linkBluetooth sets a Bluetooth address on a device, and creates the device if needed. An address belongs
// to one device at a time.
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

// uses reports whether one of the screens has a metric that starts like this.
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

func (c *Config) pull(forge string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if forge == appGitLab {
		return c.Merge
	}
	return c.Pull
}

func (c *Config) setPull(forge, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if forge == appGitLab {
		c.Merge = id
	} else {
		c.Pull = id
	}
	return c.save()
}

// appModes: "" follows light or dark of the computer, "device" the chosen device, "own" the user's colours.
var appModes = []string{"", "device", "own"}

// AppTheme holds the colours of the settings page.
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
