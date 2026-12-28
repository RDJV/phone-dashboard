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

	// Vaste versie met controlesom. Nieuwere versies en hun controlesom staan in het winget-manifest
	// van Google.PlatformTools; pas beide regels samen aan.
	adbURL = "https://dl.google.com/android/repository/platform-tools_r37.0.3-win.zip"
	adbSum = "89d108360a3bf2924d3bea837239edaccc22fd6ff5befd3787c4348a9fe4f09d"
)

// ownADBDir is de map waarin de app zelf adb zet.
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
	}
}

// hide voorkomt dat er bij elke meting een zwart venster opflitst.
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

// focusFolder opent de map in VS Code; staat hij al open, dan komt dat venster naar voren.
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

// startProgram start een andere versie van dit programma; kill stopt die weer.
func startProgram(exe string, args []string) (kill func(), err error) {
	c := exec.Command(exe, args...)
	if err := c.Start(); err != nil {
		return nil, err
	}
	return func() { c.Process.Kill(); c.Wait() }, nil
}
