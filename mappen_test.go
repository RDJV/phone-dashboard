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
		t.Errorf("nieuwe installatie: %s", got)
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
	write(old, "oud")
	if got := appDir(base); got != want || read(want) != "oud" {
		t.Errorf("de instellingen zijn niet verhuisd: %s, %q", got, read(want))
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("de oude map staat er nog")
	}
	// Een map die er al is, wordt nooit vervangen.
	write(want, "nieuw")
	write(old, "oud")
	if got := appDir(base); got != want || read(want) != "nieuw" || read(old) != "oud" {
		t.Errorf("de nieuwe map is overschreven: %s, %q", got, read(want))
	}
}

func TestIsOurs(t *testing.T) {
	for ping, want := range map[string]bool{"phone-dashboard 0.14.0": true, "telefoon-dashboard 0.13.0": true, "": false, "nginx": false} {
		if isOurs(ping) != want {
			t.Errorf("%q: %v", ping, !want)
		}
	}
}
