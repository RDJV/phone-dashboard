//go:build windows || darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlacesFromBefore(t *testing.T) {
	base := t.TempDir()
	os.Mkdir(filepath.Join(base, "vensters"), 0o755)
	for _, n := range []string{"instellingen.json", "scherm-abc-tablet-staand.json"} {
		os.WriteFile(filepath.Join(base, "vensters", n), nil, 0o600)
	}
	for range 2 { // the second start finds nothing left to rename
		dir := placesDir(base)
		for _, n := range []string{"settings.json", "screen-abc-tablet-portrait.json"} {
			if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestPlace(t *testing.T) {
	f := filepath.Join(t.TempDir(), "windows", "x.json")
	if _, ok := loadPlace(f); ok {
		t.Error("nothing has been saved yet")
	}
	want := place{X: -1500, Y: 20, W: 480, H: 300, Loose: true}
	if err := want.save(f); err != nil {
		t.Fatal(err)
	}
	if got, ok := loadPlace(f); !ok || got != want {
		t.Errorf("%+v", got)
	}
	for _, bad := range []string{"", "{", `{"X":1,"Y":1,"W":0,"H":0}`} {
		os.WriteFile(f, []byte(bad), 0o600)
		if _, ok := loadPlace(f); ok {
			t.Errorf("%q should not count", bad)
		}
	}
}
