package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) {
		t.Helper()
		f, err := openLog(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return string(b)
	}
	write("eerste\n")
	write("tweede\n")
	if got := read("log.txt"); got != "eerste\ntweede\n" {
		t.Fatalf("%q", got)
	}
	write(strings.Repeat("x", maxLog))
	write("nieuw\n")
	if got := read("log.txt"); got != "nieuw\n" {
		t.Fatalf("%d tekens in het nieuwe bestand", len(got))
	}
	if !strings.HasPrefix(read("log.1.txt"), "eerste\n") {
		t.Fatal("het oude bestand is niet bewaard")
	}
}
