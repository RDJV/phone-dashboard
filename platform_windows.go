package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const (
	useLHM     = true
	hasConsole = false
	adbHint    = "winget install Google.PlatformTools"

	// Fixed version with checksum. Newer versions and their checksums are in the winget manifest
	// of Google.PlatformTools; change both lines together.
	adbURL = "https://dl.google.com/android/repository/platform-tools_r37.0.3-win.zip"
	adbSum = "89d108360a3bf2924d3bea837239edaccc22fd6ff5befd3787c4348a9fe4f09d"
)

// ownADBDir is the folder where the app itself puts adb.
func ownADBDir() string {
	return filepath.Join(appDir(os.Getenv("LOCALAPPDATA")), "platform-tools")
}

func toolDirs() []string {
	local, x86, pf := os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")
	return []string{
		filepath.Join(local, "Microsoft", "WinGet", "Links"),
		filepath.Join(local, "Android", "Sdk", "platform-tools"),
		filepath.Join(local, "Android", "android-sdk", "platform-tools"),
		filepath.Join(x86, "Android", "android-sdk", "platform-tools"),
		ownADBDir(),
		filepath.Join(os.Getenv("SystemRoot"), "System32"),
		filepath.Join(pf, "NVIDIA Corporation", "NVSMI"),
		filepath.Join(pf, "GitHub CLI"),
		filepath.Join(pf, "glab"),
		filepath.Join(x86, "glab"),
	}
}

// hide prevents a black window from flashing up at every measurement.
func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func openWindow(url string) {
	for _, v := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		p := filepath.Join(os.Getenv(v), "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(p); err == nil && exec.Command(p, "--app="+url, "--window-size=1180,800").Start() == nil {
			return
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func openURL(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// focusFolder opens the folder in VS Code; if it is already open, that window comes to the front.
func focusFolder(ctx context.Context, dir string) {
	for _, base := range []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs"), os.Getenv("ProgramFiles")} {
		p := filepath.Join(base, "Microsoft VS Code", "Code.exe")
		if _, err := os.Stat(p); err == nil {
			startAndWait(ctx, exec.Command(p, dir))
			return
		}
	}
}

func platformTemps(context.Context) ([]Metric, *Metric) { return nil, nil }
func platformGPU(context.Context) []Metric              { return nil }
func skipMount(string, string) bool                     { return false }

// startProgram starts another version of this program; kill stops it again.
func startProgram(exe string, args []string) (kill func(), err error) {
	c := exec.Command(exe, args...)
	if err := c.Start(); err != nil {
		return nil, err
	}
	return func() { c.Process.Kill(); c.Wait() }, nil
}
