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
	adbURL     = "" // here the package manager installs adb
	adbSum     = ""
)

func ownADBDir() string { return "" }

// An app started from Finder does not know the PATH of the terminal.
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

// focusFolder opens the folder in VS Code; if it is already open, that window comes to the front.
func focusFolder(ctx context.Context, dir string) {
	startAndWait(ctx, exec.Command("open", "-b", "com.microsoft.VSCode", dir))
}

// Apple Silicon has dozens of sensors on the chip ("tdie"); the hottest one counts.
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
		all = append(all, tempMetric("sens."+t.SensorKey, tr("Sensors"), t.SensorKey, t.Temperature))
		if strings.Contains(strings.ToLower(t.SensorKey), "tdie") && t.Temperature > max {
			max = t.Temperature
		}
	}
	sortMetrics(all)
	if !math.IsInf(max, 0) {
		m := tempMetric("chip.temp", "CPU", tr("Chip temperature"), max)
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

// startProgram starts another version of this app; kill stops it again. It goes through open, because only
// then the permission for Bluetooth belongs to the new app and not to this process.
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
