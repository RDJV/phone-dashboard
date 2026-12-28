package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Commands for computers without a screen; linux/install.sh uses them.
//
//	phones                         id, state, serial number, model (separated by tabs)
//	metrics                        id, default choice (- / x / G), group, name, value
//	set -config P -serial S -items a,b -big a [-name N]
//
// The app starts itself with "window" for a window of its own; see window.go.
// Claude Code starts it with "claude-asks" when it is waiting for permission; see permission.go.
func runCLI(cmd string, args []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	setLang(envLang())
	switch cmd {
	case "window":
		runWindow(args)
	case askCommand:
		if len(args) != 1 {
			log.Fatal("folder missing")
		}
		if err := saveAsk(os.Stdin, args[0], time.Now()); err != nil {
			log.Fatal(err)
		}
	case "phones":
		if tools.find("adb") == "" {
			log.Fatal("adb not found")
		}
		out, err := output(ctx, tools.find("adb"), "devices", "-l")
		if !strings.Contains(out, "List of devices") {
			log.Fatalf("adb: %v", err)
		}
		for _, p := range parseDevices(out) {
			fmt.Printf("%s\t%s\t%s\t%s\n", p.ID, p.State, p.Serial, p.Model)
		}
	case "metrics":
		ms := measureOnce(ctx)
		pick := map[string]string{}
		for _, it := range defaultItems(ms) {
			pick[it.ID] = "x"
			if it.Big {
				pick[it.ID] = "G"
			}
		}
		for _, m := range ms {
			mark := pick[m.ID]
			if mark == "" {
				mark = "-"
			}
			fmt.Printf("%s\t%s\t%s\t%s\t%s\n", m.ID, mark, m.Group, m.Label, m.format())
		}
	case "set":
		fs := flag.NewFlagSet("set", flag.ExitOnError)
		path := fs.String("config", "", "path to config.json")
		serial := fs.String("serial", "", "serial number of the phone")
		name := fs.String("name", "", "name of the phone")
		items := fs.String("items", "", "metric ids, separated by commas")
		big := fs.String("big", "", "ids of the large metrics")
		fs.Parse(args)
		if *path == "" || *serial == "" || *items == "" {
			log.Fatal("-config, -serial and -items are required")
		}
		if err := os.MkdirAll(filepath.Dir(*path), 0o755); err != nil {
			log.Fatal(err)
		}
		cfg, err := loadConfig(*path)
		if err != nil {
			log.Fatalf("cannot read config.json: %v", err)
		}
		by := map[string]Metric{}
		for _, m := range measureOnce(ctx) {
			by[m.ID] = m
		}
		old, _ := cfg.get(phoneID(*serial)) // the colours stay when a phone is set up again
		d := DeviceConfig{Colors: old.Colors, Rotate: old.Rotate, Graph: old.Graph, Bluetooth: old.Bluetooth, Serial: *serial, Name: *name, Enabled: true, Items: []Item{}}
		bigs := "," + *big + ","
		for _, id := range strings.Split(*items, ",") {
			m, ok := by[id]
			if !ok {
				log.Fatalf("unknown metric: %s", id)
			}
			d.Items = append(d.Items, Item{ID: id, Label: m.Label, Unit: m.Unit, Kind: m.Kind, Big: strings.Contains(bigs, ","+id+",")})
		}
		if l := parseLang(os.Getenv("TD_LANG")); l != "" {
			cfg.Lang = l
		}
		if err := cfg.set(phoneID(*serial), d); err != nil {
			log.Fatal(err)
		}
	default:
		return false
	}
	return true
}

// measureOnce measures twice, because CPU and network need a difference in time.
func measureOnce(ctx context.Context) []Metric {
	s := newSampler()
	if s.claude.root != "" {
		s.claude.refresh(time.Now())
	}
	s.collect(ctx, everything)
	time.Sleep(time.Second)
	return s.collect(ctx, everything)
}

func (m Metric) format() string {
	switch {
	case m.Kind == "list":
		return tr("list")
	case m.Text != "":
		return m.Text
	case m.Unit == "tokens" && m.Value != nil:
		return fmtTokens(int64(*m.Value))
	case m.Value == nil:
		return "-"
	case m.Unit == "GB" && m.Max != nil:
		return fmt.Sprintf("%.1f / %.0f GB", *m.Value, *m.Max)
	case m.Unit == "GB" || m.Unit == "MB/s":
		return fmt.Sprintf("%.1f %s", *m.Value, m.Unit)
	}
	return fmt.Sprintf("%.0f %s", *m.Value, m.Unit)
}
