package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppDir(t *testing.T) {
	base := t.TempDir()
	want := filepath.Join(base, "phone-dashboard")
	if got := appDir(base); got != want {
		t.Errorf("new installation: %s", got)
	}
	old := filepath.Join(base, "telefoon-dashboard")
	write := func(dir, text string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(dir string) string {
		b, _ := os.ReadFile(filepath.Join(dir, "config.json"))
		return string(b)
	}
	write(old, "old")
	if got := appDir(base); got != want || read(want) != "old" {
		t.Errorf("the settings did not move: %s, %q", got, read(want))
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("the old folder is still there")
	}
	// A folder that is already there is never replaced.
	write(want, "new")
	write(old, "old")
	if got := appDir(base); got != want || read(want) != "new" || read(old) != "old" {
		t.Errorf("the new folder was overwritten: %s, %q", got, read(want))
	}
}

func TestIsOurs(t *testing.T) {
	for ping, want := range map[string]bool{"phone-dashboard 0.14.0": true, "telefoon-dashboard 0.13.0": true, "": false, "nginx": false} {
		if isOurs(ping) != want {
			t.Errorf("%q: %v", ping, !want)
		}
	}
}
