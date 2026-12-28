package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"unicode/utf16"
)

func TestWrite(t *testing.T) {
	ico, err := os.ReadFile("../../logo/telefoon-dashboard.ico")
	if err != nil {
		t.Fatal(err)
	}
	var a, b bytes.Buffer
	if err := write(&a, ico, "1.2.3"); err != nil {
		t.Fatal(err)
	}
	if err := write(&b, ico, "1.2.3"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("twee keer hetzelfde geeft een ander bestand")
	}
	for _, s := range []string{"FileDescription", appName, "1.2.3", "APP"} {
		w, _ := binary.Append(nil, binary.LittleEndian, utf16.Encode([]rune(s)))
		if !bytes.Contains(a.Bytes(), w) {
			t.Errorf("%q ontbreekt", s)
		}
	}
}
