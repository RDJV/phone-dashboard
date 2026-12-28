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

// Opdrachten voor computers zonder scherm; linux/installeer.sh gebruikt ze.
//
//	phones                         id, status, serienummer, model (tab-gescheiden)
//	metrics                        id, standaardkeuze (- / x / G), groep, naam, waarde
//	set -config P -serial S -items a,b -big a [-name N]
//
// De app start zichzelf met "venster" voor een eigen venster op Windows; zie venster_windows.go.
// Claude Code start hem met "claude-vraagt" als het op toestemming wacht; zie toestemming.go.
func runCLI(cmd string, args []string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	setLang(envLang())
	switch cmd {
	case "venster":
		runWindow(args)
	case askCommand:
		if len(args) != 1 {
			log.Fatal("map ontbreekt")
		}
		if err := saveAsk(os.Stdin, args[0], time.Now()); err != nil {
			log.Fatal(err)
		}
	case "phones":
		if tools.find("adb") == "" {
			log.Fatal("adb niet gevonden")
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
		path := fs.String("config", "", "pad naar config.json")
		serial := fs.String("serial", "", "serienummer van de telefoon")
		name := fs.String("name", "", "naam van de telefoon")
		items := fs.String("items", "", "metric-id's, gescheiden door komma's")
		big := fs.String("big", "", "metric-id's die groot staan")
		fs.Parse(args)
		if *path == "" || *serial == "" || *items == "" {
			log.Fatal("-config, -serial en -items zijn verplicht")
		}
		if err := os.MkdirAll(filepath.Dir(*path), 0o755); err != nil {
			log.Fatal(err)
		}
		cfg, err := loadConfig(*path)
		if err != nil {
			log.Fatalf("config.json is niet leesbaar: %v", err)
		}
		by := map[string]Metric{}
		for _, m := range measureOnce(ctx) {
			by[m.ID] = m
		}
		old, _ := cfg.get(phoneID(*serial)) // kleuren blijven bij opnieuw instellen staan
		d := DeviceConfig{Colors: old.Colors, Rotate: old.Rotate, Graph: old.Graph, Bluetooth: old.Bluetooth, Serial: *serial, Name: *name, Enabled: true, Items: []Item{}}
		bigs := "," + *big + ","
		for _, id := range strings.Split(*items, ",") {
			m, ok := by[id]
			if !ok {
				log.Fatalf("onbekende metric: %s", id)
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

// measureOnce meet twee keer, omdat CPU en netwerk een verschil in tijd nodig hebben.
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
		return tr("lijst", "list")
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
