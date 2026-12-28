package main

import (
	"encoding/json"
	"testing"
)

func find(ms []Metric, id string) *Metric {
	for i := range ms {
		if ms[i].ID == id {
			return &ms[i]
		}
	}
	return nil
}

func TestNvidia(t *testing.T) {
	ms := parseNvidia("0, NVIDIA GeForce RTX 3080 Ti, 78, 97, 9830, 12288, 341.20, 350.00, 71, 1875\r\n1, NVIDIA GeForce RTX 3080 Ti, 61, 40, 5120, 12288, 180.5, 350.00, [N/A], 1700\n")
	if m := find(ms, "gpu1.vram"); m == nil || *m.Value != 5 || *m.Max != 12 || m.Label != "GPU 2 VRAM" {
		t.Fatalf("%+v", m)
	}
	if m := find(ms, "gpu1.fan"); m == nil || m.Value != nil {
		t.Fatalf("%+v", m)
	}
	if m := find(ms, "gpu0.clock"); m == nil || *m.Value != 1875 {
		t.Fatalf("%+v", m)
	}
}

func TestDevices(t *testing.T) {
	ps := parseDevices("* daemon started successfully\nList of devices attached\r\nabc123  device usb:1-1 product:a5 model:SM_A520F device:a5\r\nXYZ  unauthorized usb:1-2\r\n\r\n")
	if len(ps) != 2 || ps[0].Model != "SM A520F" || ps[1].State != "unauthorized" {
		t.Fatalf("%+v", ps)
	}
}

func TestLHM(t *testing.T) {
	var n lhmNode
	json.Unmarshal([]byte(`{"Text":"Sensor","Children":[{"Text":"PC","Children":[{"Text":"AMD Ryzen 5 7600X","Children":[{"Text":"Temperatures","Children":[{"Text":"Core (Tctl/Tdie)","Value":"67,4 °C","SensorId":"/amdcpu/0/temperature/2"}]},{"Text":"Clocks","Children":[{"Text":"Core #1","Value":"5300,0 MHz"}]}]},{"Text":"Nuvoton","Children":[{"Text":"Fans","Children":[{"Text":"Fan #1","Value":"1200 RPM"}]}]}]}]}`), &n)
	ms, cpu := parseLHM(n)
	if cpu == nil || *cpu.Value != 67.4 || len(ms) != 2 || ms[0].Group != "Sensors: AMD Ryzen 5 7600X" {
		t.Fatalf("%+v %+v", cpu, ms)
	}
}

func TestIoreg(t *testing.T) {
	ms := parseIoreg(`"PerformanceStatistics" = {"In use system memory (driver)"=0,"Device Utilization %"=12,"In use system memory"=2147483648}`)
	if len(ms) != 2 || *ms[0].Value != 12 || *ms[1].Value != 2 {
		t.Fatalf("%+v", ms)
	}
}

func TestColors(t *testing.T) {
	bad := defaultColors
	bad.Sub = "red;}"
	if bad.valid() || (DeviceConfig{Colors: &bad}).colors() != defaultColors || !defaultColors.valid() {
		t.Fatal("the colour check is wrong")
	}
}
