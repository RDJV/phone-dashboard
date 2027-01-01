package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const testAddr = "C0:FF:EE:00:00:01"

// fakeRadio returns the device's side on the channel at every call.
func fakeRadio(paired ...string) (*btRadio, chan net.Conn, *atomic.Int32) {
	calls, dialed := make(chan net.Conn, 10), new(atomic.Int32)
	return &btRadio{
		paired: func() (ds []btDevice, err error) {
			for _, a := range paired {
				ds = append(ds, btDevice{a, "Tablet"})
			}
			return
		},
		dial: func(uint64) (io.ReadWriteCloser, error) {
			dialed.Add(1)
			pc, phone := net.Pipe()
			calls <- phone
			return pc, nil
		},
		setup: "test:bluetooth",
	}, calls, dialed
}

// btApp is an app with a device that should connect over Bluetooth.
func btApp(t *testing.T, radio *btRadio, usb func(string) bool) *App {
	t.Helper()
	a, _, _ := localApp(t)
	a.cfg.set("abc", DeviceConfig{Serial: "s", Name: "Test", Enabled: true, Items: []Item{}, Rotate: 42, Bluetooth: testAddr})
	a.cfg.set("other", DeviceConfig{Serial: "x", Name: "Other", Items: []Item{}, Rotate: 7})
	a.bt = newBluetooth(a.cfg, radio, a.displayRoutes(), usb)
	a.bt.retry = time.Millisecond
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); a.bt.run(ctx) }()
	t.Cleanup(func() {
		stop()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("Bluetooth does not stop")
		}
	})
	return a
}

func noUSB(string) bool { return false }

func pickUp(t *testing.T, calls chan net.Conn) net.Conn {
	t.Helper()
	select {
	case c := <-calls:
		c.SetDeadline(time.Now().Add(5 * time.Second))
		t.Cleanup(func() { c.Close() })
		return c
	case <-time.After(5 * time.Second):
		t.Fatal("the computer does not connect")
		return nil
	}
}

// phoneAsk asks a question the way Http.java does.
func phoneAsk(t *testing.T, c net.Conn, br *bufio.Reader, method, path string) (int, string) {
	t.Helper()
	if _, err := io.WriteString(c, method+" "+path+" HTTP/1.1\r\nHost: localhost:8765\r\nX-Dashboard: 1\r\nContent-Length: 0\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	r, err := http.ReadResponse(br, &http.Request{Method: method})
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return r.StatusCode, string(b)
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !f(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

// Over Bluetooth nothing more can be reached than over the cable, and only the device's own screen.
func TestBluetoothReach(t *testing.T) {
	radio, calls, _ := fakeRadio(testAddr)
	a := btApp(t, radio, noUSB)
	c := pickUp(t, calls)
	br := bufio.NewReader(c)
	if code, body := phoneAsk(t, c, br, "GET", "/d/bluetooth?window"); code != 200 || !strings.Contains(body, "<title>Dashboard</title>") {
		t.Errorf("screen: %d", code)
	}
	for _, id := range []string{"bluetooth", "other", "abc"} {
		code, body := phoneAsk(t, c, br, "GET", "/stats/"+id)
		var got struct{ Rotate int }
		if json.Unmarshal([]byte(body), &got); code != 200 || got.Rotate != 42 {
			t.Errorf("%s: %d, rotate %d", id, code, got.Rotate)
		}
	}
	// The app asks for this to keep the connection open, see Computers.java. Only 503 means that the phone is not linked.
	if code, _ := phoneAsk(t, c, br, "GET", "/ping"); code != http.StatusNotFound {
		t.Errorf("sign of life: %d", code)
	}
	read, write := settingsAPI(t)
	for _, r := range append(read, write...) {
		if code, _ := phoneAsk(t, c, br, r[0], r[1]); code != http.StatusNotFound {
			t.Errorf("%s %s over Bluetooth: %d", r[0], r[1], code)
		}
	}
	if open, _ := a.bt.status("abc"); !open {
		t.Error("should count as connected")
	}
}

func TestBluetoothReconnects(t *testing.T) {
	radio, calls, _ := fakeRadio(testAddr)
	a := btApp(t, radio, noUSB)
	pickUp(t, calls).Close()
	c := pickUp(t, calls)
	if code, _ := phoneAsk(t, c, bufio.NewReader(c), "GET", "/stats/x"); code != 200 {
		t.Error("after connecting again:", code)
	}
	// Turning it off closes the connection at once.
	d, _ := a.cfg.get("abc")
	d.Enabled = false
	a.cfg.set("abc", d)
	a.bt.refresh()
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Error("after turning off:", err)
	}
	eventually(t, "still counts as connected", func() bool { open, _ := a.bt.status("abc"); return !open })
}

func TestBluetoothNeverCallsUnpaired(t *testing.T) {
	radio, _, dialed := fakeRadio("C0:FF:EE:00:00:02")
	a := btApp(t, radio, noUSB)
	eventually(t, "no explanation about pairing", func() bool { _, err := a.bt.status("abc"); return err != "" })
	time.Sleep(20 * time.Millisecond)
	if n := dialed.Load(); n != 0 {
		t.Errorf("called %d times", n)
	}
}

func TestUSBGoesFirst(t *testing.T) {
	var cable atomic.Bool
	radio, calls, dialed := fakeRadio(testAddr)
	cable.Store(true)
	a := btApp(t, radio, func(string) bool { return cable.Load() })
	time.Sleep(20 * time.Millisecond)
	if dialed.Load() != 0 {
		t.Error("calls while the cable is plugged in")
	}
	cable.Store(false)
	a.bt.refresh()
	c := pickUp(t, calls)
	cable.Store(true)
	a.bt.refresh()
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Error("with the cable plugged in:", err)
	}
}

func TestBluetoothSettings(t *testing.T) {
	a, config, _ := localApp(t)
	radio, _, _ := fakeRadio(testAddr)
	a.bt = newBluetooth(a.cfg, radio, a.displayRoutes(), noUSB)
	h := newServer(a.settingsRoutes()).Handler
	do := func(method, path, body string) int {
		r := httptest.NewRequest(method, "http://localhost:8790"+path, strings.NewReader(body))
		r.Header.Set("X-Dashboard", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	saved := func(id string) DeviceConfig {
		c, err := loadConfig(config)
		if err != nil {
			t.Fatal(err)
		}
		d, _ := c.get(id)
		return d
	}
	if b := ask(h, "GET", "localhost:8790", "/api/bluetooth", "").Body.String(); !strings.Contains(b, testAddr) || !strings.Contains(b, `"supported":true`) {
		t.Error(b)
	}
	for body, want := range map[string]int{
		"{": 400, `{"addr":"x"}`: 404, `{"addr":"C0:FF:EE:00:00:09"}`: 404, `{"addr":"` + testAddr + `","id":"gone"}`: 404,
	} {
		if got := do("POST", "/api/bluetooth", body); got != want {
			t.Errorf("%s: %d", body, got)
		}
	}
	// A new device without USB.
	if got := do("POST", "/api/bluetooth", `{"addr":"`+testAddr+`"}`); got != 204 {
		t.Fatal(got)
	}
	own := phoneID(testAddr)
	if d := saved(own); d.Bluetooth != testAddr || d.Name != "Tablet" || !d.Enabled || d.Items != nil {
		t.Errorf("%+v", d)
	}
	// Set on a known device, the address moves; a device belongs to one screen.
	if got := do("POST", "/api/bluetooth", `{"addr":"`+testAddr+`","id":"abc"}`); got != 204 {
		t.Fatal(got)
	}
	if d := saved("abc"); d.Bluetooth != testAddr || d.Serial != "s" || d.Name != "Test" || saved(own).Bluetooth != "" {
		t.Errorf("%+v", d)
	}
	// Saving other settings leaves Bluetooth alone.
	if got := do("PUT", "/api/device/abc", `{"name":"Nieuw","enabled":true,"items":[]}`); got != 204 {
		t.Fatal(got)
	}
	if d := saved("abc"); d.Bluetooth != testAddr || d.Name != "Nieuw" {
		t.Errorf("%+v", d)
	}
	if got := do("DELETE", "/api/device/abc/bluetooth", ""); got != 204 || saved("abc").Bluetooth != "" || saved("abc").Name != "Nieuw" {
		t.Errorf("disconnecting: %d %+v", got, saved("abc"))
	}
}

func TestBTAddr(t *testing.T) {
	a, err := parseBTAddr("C0:FF:EE:00:0A:01")
	if err != nil || a != 0xC0FFEE000A01 || formatBTAddr(a) != "C0:FF:EE:00:0A:01" {
		t.Errorf("%x %v %s", a, err, formatBTAddr(a))
	}
	for _, bad := range []string{"", "C0:FF:EE:00:0A", "c0:ff:ee:00:0a:01", "C0FFEE000A01"} {
		if _, err := parseBTAddr(bad); err == nil {
			t.Error(bad)
		}
	}
}

func TestBluetoothHelpers(t *testing.T) {
	a, _, _ := localApp(t)
	h := newServer(a.settingsRoutes()).Handler
	post := func(path string) int { return ask(h, "POST", "localhost:8790", path, "1").Code }
	if got := post("/api/bluetooth/settings"); got != http.StatusNotImplemented {
		t.Errorf("without Bluetooth: %d", got)
	}
	opened := ""
	a.opener.url = func(u string) error { opened = u; return nil }
	a.bt.radio, _, _ = fakeRadio()
	if got := post("/api/bluetooth/settings"); got != 204 || opened != "test:bluetooth" {
		t.Errorf("%d %q", got, opened)
	}
	a.bt.radio.paired = func() ([]btDevice, error) { return nil, errNoAccess }
	if b := ask(h, "GET", "localhost:8790", "/api/bluetooth", "").Body.String(); !strings.Contains(b, `"devices":[]`) || !strings.Contains(b, btAdvice(errNoAccess)[:20]) {
		t.Error("without permission:", b)
	}
	// Installing only works on a device that is on the cable.
	if err := a.phones.installApp(context.Background(), "abc", []byte("x")); err != errNoCable {
		t.Error(err)
	}
}
