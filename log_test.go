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
	write("first\n")
	write("second\n")
	if got := read("log.txt"); got != "first\nsecond\n" {
		t.Fatalf("%q", got)
	}
	write(strings.Repeat("x", maxLog))
	write("new\n")
	if got := read("log.txt"); got != "new\n" {
		t.Fatalf("%d characters in the new file", len(got))
	}
	if !strings.HasPrefix(read("log.1.txt"), "first\n") {
		t.Fatal("the old file was not kept")
	}
}
