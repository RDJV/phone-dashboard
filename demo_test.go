package main

import (
	"bytes"
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write docs/demo.html again")

// demoPage makes the example on the download page: the real phone screen, with docs/demo.js instead of a computer.
func demoPage(t *testing.T) []byte {
	t.Helper()
	page, err := webFS.ReadFile("web/display.html")
	if err != nil {
		t.Fatal(err)
	}
	demo, err := os.ReadFile("docs/demo.js")
	if err != nil {
		t.Fatal(err)
	}
	put := func(old, new string) {
		if bytes.Count(page, []byte(old)) != 1 {
			t.Fatalf("web/display.html does not have %q once", old)
		}
		page = bytes.Replace(page, []byte(old), []byte(new), 1)
	}
	put(`<html><head><meta charset="utf-8">`, `<html><head><meta charset="utf-8">
<!-- Made from web/display.html, web/lang and docs/demo.js. Do not edit; run: go test -run TestDemoPage . -update -->
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'">`)
	put("<title>Dashboard</title>", "<title>Phone Dashboard: example with made-up data</title>")
	put("LOGO_URI", "logo.svg")
	put("/*TEXTS*/{}", "TEXTS")
	put("<script>\n", "<script>\nvar TEXTS=/*TEXTS*/{};\n"+string(demo)+"</script>\n<script>\n")
	return withTexts(page)
}

func TestDemoPage(t *testing.T) {
	want := demoPage(t)
	if *update {
		if err := os.WriteFile("docs/demo.html", want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile("docs/demo.html"); !bytes.Equal(got, want) {
		t.Error("docs/demo.html is out of date; run: go test -run TestDemoPage . -update")
	}
	demo, _ := os.ReadFile("docs/demo.js")
	used := regexp.MustCompile(`\btr\('([^']*)'\)`).FindAllStringSubmatch(string(demo), -1)
	if len(used) < 30 {
		t.Fatal("too few texts found:", len(used))
	}
	for l, m := range texts {
		for _, u := range used {
			if m[u[1]] == "" {
				t.Errorf("%s lacks %q", l, u[1])
			}
		}
	}
	if s := string(want); strings.Contains(s, "http://") || strings.Contains(s, "https://") {
		t.Error("the example refers to another site")
	}
}
