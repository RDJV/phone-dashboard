//go:build windows || darwin

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlace(t *testing.T) {
	f := filepath.Join(t.TempDir(), "vensters", "x.json")
	if _, ok := loadPlace(f); ok {
		t.Error("er is nog niets bewaard")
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
			t.Errorf("%q hoort niet te gelden", bad)
		}
	}
}
