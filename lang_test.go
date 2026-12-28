package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var weekdays = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// sourceTexts verzamelt de Engelse teksten uit de code en de pagina's.
func sourceTexts(t *testing.T) map[string]bool {
	t.Helper()
	keys := map[string]bool{}
	for _, d := range weekdays {
		keys[d] = true
	}
	scan := func(pattern string, res ...string) {
		files, _ := filepath.Glob(pattern)
		if len(files) == 0 {
			t.Fatal("geen bestanden: ", pattern)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			src := regexp.MustCompile(`(?m)^\s*//.*$`).ReplaceAllString(string(b), "")
			for _, re := range res {
				for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(src, -1) {
					if m[1] != "" {
						keys[m[1]] = true
					}
				}
			}
		}
	}
	scan("*.go", `\btr\("[^"]*", "([^"]*)"\)`)
	scan("web/*.html", `\btr?\('[^']*','([^']*)'\)`, `\['[^']*','([^']*)'\]`, `\['[^'|]+\|([^']+)','#`)
	for _, l := range langs { // de lijst met talen zelf
		delete(keys, map[string]string{"nl": "Nederlands", "en": "English", "de": "Deutsch", "fr": "Français", "es": "Español", "it": "Italiano", "nb": "Norsk", "sv": "Svenska"}[l])
	}
	return keys
}

func TestTranslations(t *testing.T) {
	keys := sourceTexts(t)
	if len(keys) < 150 {
		t.Fatal("te weinig teksten gevonden:", len(keys))
	}
	verbs := regexp.MustCompile(`%[a-z]|\{n\}`)
	for l, m := range texts {
		for k := range keys {
			s := m[k]
			if s == "" {
				t.Errorf("%s mist %q", l, k)
				continue
			}
			if strings.Join(verbs.FindAllString(s, -1), "") != strings.Join(verbs.FindAllString(k, -1), "") {
				t.Errorf("%s: %q heeft andere invulplekken dan %q", l, s, k)
			}
			if strings.HasSuffix(k, " ") != strings.HasSuffix(s, " ") {
				t.Errorf("%s: spatie aan het eind klopt niet bij %q", l, k)
			}
		}
		for k := range m {
			if !keys[k] {
				t.Errorf("%s: %q wordt niet meer gebruikt", l, k)
			}
		}
	}
}

func TestPagesGetTexts(t *testing.T) {
	for _, p := range []string{"settings.html", "display.html"} {
		b, _ := webFS.ReadFile("web/" + p)
		s := string(withTexts(b))
		if strings.Contains(s, "/*TEXTS*/") || !strings.Contains(s, texts["de"]["Not connected"]) && p == "settings.html" ||
			!strings.Contains(s, texts["de"]["Connecting to computer…"]) && p == "display.html" {
			t.Errorf("%s krijgt geen vertalingen", p)
		}
	}
}

func TestLang(t *testing.T) {
	defer setLang("nl")
	for in, want := range map[string]string{"nl_NL.UTF-8": "nl", "nn_NO": "nb", "no": "nb", "de": "de", "C.UTF-8": "", "": "", "pt_BR": ""} {
		if got := parseLang(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	setLang("de")
	if s := fmtTokens(1_500_000); s != "1,5 Mio." {
		t.Error(s)
	}
	ms := parseNvidia("0, A, 1, 1, 1, 1, 1, 1, 1, 1\n1, B, 1, 1, 1, 1, 1, 1, 1, 1\n")
	if m := find(ms, "gpu1.temp"); m.Label != "GPU-2-Temperatur" {
		t.Error(m.Label)
	}
	setLang("fr")
	if m := find(parseNvidia("0, A, 1, 1, 1, 1, 1, 1, 1, 1\n"), "gpu0.temp"); m.Label != "Température GPU" {
		t.Error(m.Label)
	}
	setLang("xx") // onbekend in config.json
	if curLang() != "en" {
		t.Error(curLang())
	}
}

// De wizard voor Linux heeft eigen vertalingen in linux/talen.
func TestInstallerTranslations(t *testing.T) {
	b, err := os.ReadFile("linux/installeer.sh")
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, m := range regexp.MustCompile(`\$\(t ("[^"]*"|\w+) ("[^"]*"|\w+)\)`).FindAllStringSubmatch(string(b), -1) {
		keys[strings.Trim(m[2], `"`)] = true
	}
	if len(keys) < 30 {
		t.Fatal("te weinig teksten gevonden:", len(keys))
	}
	for _, l := range langs[2:] {
		b, err := os.ReadFile("linux/talen/" + l + ".sh")
		if err != nil {
			t.Error(err)
			continue
		}
		for k := range keys {
			if !strings.Contains(string(b), `["`+k+`"]="`) {
				t.Errorf("%s mist %q", l, k)
			}
		}
		n := strings.Count(string(b), `"]="`)
		if n != len(keys) {
			t.Errorf("%s heeft %d teksten, verwacht %d", l, n, len(keys))
		}
	}
}
