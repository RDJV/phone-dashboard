package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var weekdays = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// sourceTexts collects the English texts from the code and the pages.
func sourceTexts(t *testing.T) map[string]bool {
	t.Helper()
	keys := map[string]bool{}
	for _, d := range weekdays {
		keys[d] = true
	}
	scan := func(pattern string, res ...string) {
		files, _ := filepath.Glob(pattern)
		if len(files) == 0 {
			t.Fatal("no files: ", pattern)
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
	scan("*.go", `\btr\("([^"]*)"\)`)
	scan("web/*.html", `\b(?:tr?|n)\('([^']*)'\)`)
	return keys
}

func TestTranslations(t *testing.T) {
	keys := sourceTexts(t)
	if len(keys) < 150 {
		t.Fatal("too few texts found:", len(keys))
	}
	verbs := regexp.MustCompile(`%[a-z]|\{n\}`)
	for l, m := range texts {
		for k := range keys {
			s := m[k]
			if s == "" {
				t.Errorf("%s lacks %q", l, k)
				continue
			}
			if strings.Join(verbs.FindAllString(s, -1), "") != strings.Join(verbs.FindAllString(k, -1), "") {
				t.Errorf("%s: %q has other placeholders than %q", l, s, k)
			}
			if strings.HasSuffix(k, " ") != strings.HasSuffix(s, " ") {
				t.Errorf("%s: the space at the end is wrong for %q", l, k)
			}
		}
		for k := range m {
			if !keys[k] {
				t.Errorf("%s: %q is no longer used", l, k)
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
			t.Errorf("%s gets no translations", p)
		}
	}
}

func TestLang(t *testing.T) {
	defer setLang("en")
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
	setLang("xx") // unknown in config.json
	if curLang() != "en" {
		t.Error(curLang())
	}
}

// The wizard for Linux has translations of its own in linux/lang.
func TestInstallerTranslations(t *testing.T) {
	b, err := os.ReadFile("linux/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for _, m := range regexp.MustCompile(`\$\(t ("[^"]*"|\w+)\)`).FindAllStringSubmatch(string(b), -1) {
		keys[strings.Trim(m[1], `"`)] = true
	}
	if len(keys) < 30 {
		t.Fatal("too few texts found:", len(keys))
	}
	for _, l := range langs[1:] {
		b, err := os.ReadFile("linux/lang/" + l + ".sh")
		if err != nil {
			t.Error(err)
			continue
		}
		for k := range keys {
			if !strings.Contains(string(b), `["`+k+`"]="`) {
				t.Errorf("%s lacks %q", l, k)
			}
		}
		n := strings.Count(string(b), `"]="`)
		if n != len(keys) {
			t.Errorf("%s has %d texts, want %d", l, n, len(keys))
		}
	}
}

// androidTexts reads the texts of the Android app in one language.
func androidTexts(t *testing.T, lang string) map[string]string {
	t.Helper()
	dir := "values"
	if lang != "en" {
		dir += "-" + lang
	}
	b, err := os.ReadFile("android/res/" + dir + "/strings.xml")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, s := range regexp.MustCompile(`<string name="(\w+)">([^<]+)</string>`).FindAllStringSubmatch(string(b), -1) {
		m[s[1]] = s[2]
	}
	return m
}

func TestAndroidTranslations(t *testing.T) {
	english := androidTexts(t, "en")
	if len(english) < 20 {
		t.Fatal("too few texts found:", len(english))
	}
	for l := range texts {
		m := androidTexts(t, l)
		for k := range english {
			if m[k] == "" {
				t.Errorf("%s lacks %s", l, k)
			}
		}
		for k := range m {
			if english[k] == "" {
				t.Errorf("%s has %s, which is not in English", l, k)
			}
		}
	}
}

// The download page has every text in every language, and names the buttons as the program and the app do.
func TestDownloadPage(t *testing.T) {
	b, err := os.ReadFile("docs/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	block := regexp.MustCompile(`(?s)id="texts">(.*?)</script>`).FindStringSubmatch(page)
	if block == nil {
		t.Fatal("no texts on the page")
	}
	var all map[string]map[string]string
	if err := json.Unmarshal([]byte(block[1]), &all); err != nil {
		t.Fatal(err)
	}
	if len(all) != len(texts)+1 {
		t.Errorf("%d languages, want %d", len(all), len(texts)+1)
	}
	used := regexp.MustCompile(`data-t="(\w+)"`).FindAllStringSubmatch(page, -1)
	if len(used) < 20 {
		t.Fatal("too few texts used:", len(used))
	}
	for l, m := range all {
		for _, u := range append(used, []string{"", "copied"}, []string{"", "aclaude"}, []string{"", "agit"}, []string{"", "ahardware"}) {
			if m[u[1]] == "" {
				t.Errorf("%s lacks %s", l, u[1])
			}
		}
		for text, buttons := range map[string][]string{"w3": {"Add a phone", "Connect with a QR code"}, "m4": {"Connect a phone"}} {
			for _, name := range buttons {
				if l != "en" {
					name = texts[l][name]
				}
				if name == "" || !strings.Contains(m[text], name) {
					t.Errorf("%s: %s does not name the button %q", l, text, name)
				}
			}
		}
		if scan := androidTexts(t, l)["scan_button"]; scan == "" || !strings.Contains(m["w4"], scan) {
			t.Errorf("%s: w4 does not name the button %q", l, scan)
		}
	}
}
