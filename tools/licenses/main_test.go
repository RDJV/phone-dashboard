package main

import (
	"os"
	"testing"
)

func TestUpToDate(t *testing.T) {
	want, err := collect("../..")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../" + output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s is niet bijgewerkt; draai: go run ./tools/licenses", output)
	}
}
