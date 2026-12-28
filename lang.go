package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
)

// Nederlands en Engels staan als paar bij elkaar in de code: tr("Nederlands", "English").
// De andere talen staan in web/lang/<taal>.json, met de Engelse tekst als sleutel.
var langs = []string{"nl", "en", "de", "fr", "es", "it", "nb", "sv"}

var texts = loadTexts()

func loadTexts() map[string]map[string]string {
	all := map[string]map[string]string{}
	for _, l := range langs[2:] {
		b, err := webFS.ReadFile("web/lang/" + l + ".json")
		if err != nil {
			panic(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			panic(l + ": " + err.Error())
		}
		all[l] = m
	}
	return all
}

var lang atomic.Value

func curLang() string {
	if l, ok := lang.Load().(string); ok {
		return l
	}
	return "nl"
}

func setLang(l string) {
	if !validLang(l) {
		l = "en"
	}
	lang.Store(l)
}

func validLang(l string) bool { return slices.Contains(langs, l) }

func tr(nl, en string) string {
	l := curLang()
	if l == "nl" {
		return nl
	}
	if s := texts[l][en]; s != "" {
		return s
	}
	return en
}

// withTexts zet in een pagina de vertalingen die daar voorkomen.
func withTexts(page []byte) []byte {
	out := map[string]map[string]string{}
	for l, m := range texts {
		out[l] = map[string]string{}
		for en, s := range m {
			if bytes.Contains(page, []byte("'"+en+"'")) || bytes.Contains(page, []byte("|"+en+"'")) {
				out[l][en] = s
			}
		}
	}
	b, _ := json.Marshal(out)
	return bytes.Replace(page, []byte("/*TEXTS*/{}"), b, 1)
}

// parseLang maakt van bijvoorbeeld "nl_NL.UTF-8" de taal "nl", of "" als we die niet kennen.
func parseLang(s string) string {
	l := strings.ToLower(s)
	if i := strings.IndexAny(l, "_-.@"); i >= 0 {
		l = l[:i]
	}
	if l == "no" || l == "nn" {
		l = "nb"
	}
	if !validLang(l) {
		return ""
	}
	return l
}

// envLang leidt de taal af uit de omgeving; TD_LANG gaat voor.
func envLang() string {
	for _, k := range []string{"TD_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			if l := parseLang(v); l != "" {
				return l
			}
			return "en"
		}
	}
	return "en"
}

func decimal(s string) string {
	if curLang() == "en" {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}

func fmtTokens(n int64) string {
	switch {
	case n >= 999_500:
		return decimal(fmt.Sprintf("%.1f", float64(n)/1e6)) + tr(" mln", "M")
	case n >= 1000:
		return fmt.Sprintf("%.0fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
