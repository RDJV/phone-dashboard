package main

import (
	"testing"
	"time"
)

func TestUsage(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.Local) // Sunday
	out := `{"type":"system"}
{"type":"assistant","usage_report":{"session":{},"rate_limits":{"limits":[
` // a broken line is skipped
	line := `{"type":"assistant","usage_report":{"session":{},"rate_limits":{"limits":[` +
		`{"kind":"session","group":"session","percent":42.4,"resets_at":"` + now.Add(2*time.Hour).UTC().Format(time.RFC3339Nano) + `","severity":"normal","is_active":true},` +
		`{"kind":"weekly_all","group":"weekly","percent":81,"resets_at":"` + now.Add(48*time.Hour).UTC().Format(time.RFC3339) + `"},` +
		`{"kind":"weekly_scoped","group":"weekly","percent":10,"resets_at":null,"scope":{"model":{"display_name":"Opus"}}},` +
		`{"kind":"something","group":"new","percent":"x"}]}}}`
	rows, st := parseUsage(out + line)
	if st != usageOK || len(rows) != 3 {
		t.Fatal(st, rows)
	}
	setLang("nl")
	defer setLang("en")
	ms := limitMetrics(rows, st, now)
	if m := find(ms, "claude.limit.session"); *m.Value != 42.4 || m.Note != "reset 14:00" {
		t.Fatalf("%+v", m)
	}
	if m := find(ms, "claude.limit.week"); *m.Value != 81 || m.Note != "reset di 12:00" {
		t.Fatalf("%+v", m)
	}
	if m := find(ms, "claude.limit.week.opus"); m == nil || m.Label != "Weeklimiet Opus" {
		t.Fatalf("%+v", m)
	}
	if l := find(ms, "claude.limits").Rows; len(l) != 3 || l[0].Value != "42%" {
		t.Fatalf("%+v", l)
	}
	// After the reset the old percentage disappears.
	if m := find(limitMetrics(rows, st, now.Add(3*time.Hour)), "claude.limit.session"); m.Value != nil {
		t.Fatalf("%+v", m)
	}
	if _, st := parseUsage(`{"type":"assistant","usage_report":{"rate_limits":null}}`); st != usageNoPlan {
		t.Fatal(st)
	}
}
