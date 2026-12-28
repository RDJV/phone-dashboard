package main

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/shirou/gopsutil/v4/sensors"
)

const (
	useLHM     = false
	hasConsole = true
	adbHint    = "brew install --cask android-platform-tools"
	adbURL     = "" // hier installeert de pakketbeheerder adb
	adbSum     = ""
)

func ownADBDir() string { return "" }

// Een app die vanuit Finder start kent het PATH van de terminal niet.
func toolDirs() []string {
	home, _ := os.UserHomeDir()
	return []string{"/opt/homebrew/bin", "/usr/local/bin", filepath.Join(home, "Library/Android/sdk/platform-tools")}
}

func hide(*exec.Cmd) {}

func openWindow(url string) {
	for _, a := range []string{"Google Chrome", "Microsoft Edge"} {
		if _, err := os.Stat("/Applications/" + a + ".app"); err == nil {
			if exec.Command("open", "-na", a, "--args", "--app="+url, "--window-size=1180,800").Run() == nil {
				return
			}
		}
	}
	exec.Command("open", url).Run()
}

func openURL(url string) error { return exec.Command("open", url).Run() }

// focusFolder opent de map in VS Code; staat hij al open, dan komt dat venster naar voren.
func focusFolder(ctx context.Context, dir string) {
	startAndWait(ctx, exec.Command("open", "-b", "com.microsoft.VSCode", dir))
}

// Apple Silicon heeft tientallen sensoren op de chip ("tdie"); de warmste telt.
func platformTemps(ctx context.Context) (all []Metric, chip *Metric) {
	ts, err := sensors.TemperaturesWithContext(ctx)
	if err != nil {
		return nil, nil
	}
	max := math.Inf(-1)
	for _, t := range ts {
		if t.Temperature <= 0 || t.Temperature > 130 {
			continue
		}
		all = append(all, tempMetric("sens."+t.SensorKey, tr("Sensoren", "Sensors"), t.SensorKey, t.Temperature))
		if strings.Contains(strings.ToLower(t.SensorKey), "tdie") && t.Temperature > max {
			max = t.Temperature
		}
	}
	sortMetrics(all)
	if !math.IsInf(max, 0) {
		m := tempMetric("chip.temp", "CPU", tr("Chip temperatuur", "Chip temperature"), max)
		chip = &m
	}
	return
}

func platformGPU(ctx context.Context) []Metric {
	out, err := output(ctx, "/usr/sbin/ioreg", "-r", "-d", "1", "-w", "0", "-c", "IOAccelerator")
	if err != nil {
		return nil
	}
	return parseIoreg(out)
}

func skipMount(m, _ string) bool { return m != "/" && !strings.HasPrefix(m, "/Volumes/") }

// startProgram start een andere versie van deze app; kill stopt die weer. Het gaat via open, want alleen
// dan hoort de toestemming voor Bluetooth bij de nieuwe app en niet bij dit proces.
func startProgram(app string, args []string) (kill func(), err error) {
	if err := exec.Command("open", append([]string{"-n", app, "--args"}, args...)...).Run(); err != nil {
		return nil, err
	}
	return func() {
		out, _ := exec.Command("pgrep", "-f", programIn(app)).Output()
		for _, f := range strings.Fields(string(out)) {
			if pid, _ := strconv.Atoi(f); pid > 0 && pid != os.Getpid() {
				syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}, nil
}
