package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/shirou/gopsutil/v4/sensors"
)

const (
	useLHM     = false
	hasConsole = true
	adbHint    = "sudo apt install adb"
	adbURL     = "" // hier installeert de pakketbeheerder adb
	adbSum     = ""
)

func ownADBDir() string { return "" }

func toolDirs() []string { return []string{"/usr/bin", "/usr/local/bin"} }
func hide(*exec.Cmd)     {}
func openWindow(url string) {
	exec.Command("xdg-open", url).Start()
}

func openURL(url string) error { return exec.Command("xdg-open", url).Start() }

// focusFolder opent de map in VS Code; staat hij al open, dan komt dat venster naar voren.
func focusFolder(ctx context.Context, dir string) {
	if p, err := exec.LookPath("code"); err == nil {
		startAndWait(ctx, exec.Command(p, dir))
	}
}

func platformTemps(ctx context.Context) (all []Metric, cpu *Metric) {
	ts, _ := sensors.TemperaturesWithContext(ctx) // geeft ook bij een fout de leesbare sensoren
	for _, t := range ts {
		if t.Temperature <= 0 || t.Temperature > 130 {
			continue
		}
		all = append(all, tempMetric("sens."+t.SensorKey, tr("Sensoren", "Sensors"), t.SensorKey, t.Temperature))
		k := strings.ToLower(t.SensorKey)
		if cpu == nil && (strings.Contains(k, "tctl") || strings.Contains(k, "package") || strings.Contains(k, "cpu_thermal")) {
			m := tempMetric("cpu.temp", "CPU", tr("CPU temperatuur", "CPU temperature"), t.Temperature)
			cpu = &m
		}
	}
	sortMetrics(all)
	return
}

func platformGPU(context.Context) []Metric { return nil }
func skipMount(m, fs string) bool {
	return fs == "squashfs" || fs == "overlay" || strings.HasPrefix(m, "/boot") || strings.HasPrefix(m, "/etc/")
}

// startProgram is er niet: op Linux werkt het programma zichzelf niet bij.
func startProgram(string, []string) (kill func(), err error) { return nil, errors.ErrUnsupported }
