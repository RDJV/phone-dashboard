package main

import "testing"

func TestMacPlace(t *testing.T) {
	work := nsRect{0, 60, 1440, 800}
	for _, c := range []struct {
		name string
		got  nsRect
		want nsRect
	}{
		{"middle", macPlace(work, 1180, 700, false), nsRect{130, 110, 1180, 700}},
		{"too big", macPlace(work, 5000, 5000, false), work},
		{"bottom right", macPlace(work, 480, 300, true), nsRect{936, 84, 480, 300}},
		{"panel too big", macPlace(work, 5000, 5000, true), work},
	} {
		if c.got != c.want {
			t.Errorf("%s: %v, want %v", c.name, c.got, c.want)
		}
	}
	if !reachable(nsRect{1390, 84, 480, 300}, []nsRect{work}) || reachable(nsRect{1420, 84, 480, 300}, []nsRect{work}) || reachable(nsRect{0, 0, 10, 10}, nil) {
		t.Error("reachable")
	}
}
