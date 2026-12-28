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

// fakeRadio geeft bij elke oproep de kant van het toestel terug op het kanaal.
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

// btApp is een app met een toestel dat via Bluetooth hoort te verbinden.
func btApp(t *testing.T, radio *btRadio, usb func(string) bool) *App {
	t.Helper()
	a, _, _ := localApp(t)
	a.cfg.set("abc", DeviceConfig{Serial: "s", Name: "Test", Enabled: true, Items: []Item{}, Rotate: 42, Bluetooth: testAddr})
	a.cfg.set("ander", DeviceConfig{Serial: "x", Name: "Ander", Items: []Item{}, Rotate: 7})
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
			t.Error("Bluetooth stopt niet")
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
		t.Fatal("de computer verbindt niet")
		return nil
	}
}

// phoneAsk stelt een vraag zoals Http.java dat doet.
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

// Via Bluetooth is er niet meer bereikbaar dan via de kabel, en alleen het eigen scherm.
func TestBluetoothReach(t *testing.T) {
	radio, calls, _ := fakeRadio(testAddr)
	a := btApp(t, radio, noUSB)
	c := pickUp(t, calls)
	br := bufio.NewReader(c)
	if code, body := phoneAsk(t, c, br, "GET", "/d/bluetooth?venster"); code != 200 || !strings.Contains(body, "<title>Dashboard</title>") {
		t.Errorf("scherm: %d", code)
	}
	for _, id := range []string{"bluetooth", "ander", "abc"} {
		code, body := phoneAsk(t, c, br, "GET", "/stats/"+id)
		var got struct{ Rotate int }
		if json.Unmarshal([]byte(body), &got); code != 200 || got.Rotate != 42 {
			t.Errorf("%s: %d, wisseltijd %d", id, code, got.Rotate)
		}
	}
	read, write := settingsAPI(t)
	for _, r := range append(read, write...) {
		if code, _ := phoneAsk(t, c, br, r[0], r[1]); code != http.StatusNotFound {
			t.Errorf("%s %s via Bluetooth: %d", r[0], r[1], code)
		}
	}
	if open, _ := a.bt.status("abc"); !open {
		t.Error("hoort als verbonden te gelden")
	}
}

func TestBluetoothReconnects(t *testing.T) {
	radio, calls, _ := fakeRadio(testAddr)
	a := btApp(t, radio, noUSB)
	pickUp(t, calls).Close()
	c := pickUp(t, calls)
	if code, _ := phoneAsk(t, c, bufio.NewReader(c), "GET", "/stats/x"); code != 200 {
		t.Error("na opnieuw verbinden:", code)
	}
	// Uitzetten verbreekt de verbinding meteen.
	d, _ := a.cfg.get("abc")
	d.Enabled = false
	a.cfg.set("abc", d)
	a.bt.refresh()
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Error("na uitzetten:", err)
	}
	eventually(t, "geldt nog als verbonden", func() bool { open, _ := a.bt.status("abc"); return !open })
}

func TestBluetoothNeverCallsUnpaired(t *testing.T) {
	radio, _, dialed := fakeRadio("C0:FF:EE:00:00:02")
	a := btApp(t, radio, noUSB)
	eventually(t, "geen uitleg over koppelen", func() bool { _, err := a.bt.status("abc"); return err != "" })
	time.Sleep(20 * time.Millisecond)
	if n := dialed.Load(); n != 0 {
		t.Errorf("%d keer gebeld", n)
	}
}

func TestUSBGoesFirst(t *testing.T) {
	var cable atomic.Bool
	radio, calls, dialed := fakeRadio(testAddr)
	cable.Store(true)
	a := btApp(t, radio, func(string) bool { return cable.Load() })
	time.Sleep(20 * time.Millisecond)
	if dialed.Load() != 0 {
		t.Error("belt terwijl de kabel erin zit")
	}
	cable.Store(false)
	a.bt.refresh()
	c := pickUp(t, calls)
	cable.Store(true)
	a.bt.refresh()
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Error("met de kabel erin:", err)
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
		"{": 400, `{"addr":"x"}`: 404, `{"addr":"C0:FF:EE:00:00:09"}`: 404, `{"addr":"` + testAddr + `","id":"weg"}`: 404,
	} {
		if got := do("POST", "/api/bluetooth", body); got != want {
			t.Errorf("%s: %d", body, got)
		}
	}
	// Een nieuw toestel zonder USB.
	if got := do("POST", "/api/bluetooth", `{"addr":"`+testAddr+`"}`); got != 204 {
		t.Fatal(got)
	}
	own := phoneID(testAddr)
	if d := saved(own); d.Bluetooth != testAddr || d.Name != "Tablet" || !d.Enabled || d.Items != nil {
		t.Errorf("%+v", d)
	}
	// Bij een bekend toestel gezet, verhuist het adres; een toestel hoort bij een scherm.
	if got := do("POST", "/api/bluetooth", `{"addr":"`+testAddr+`","id":"abc"}`); got != 204 {
		t.Fatal(got)
	}
	if d := saved("abc"); d.Bluetooth != testAddr || d.Serial != "s" || d.Name != "Test" || saved(own).Bluetooth != "" {
		t.Errorf("%+v", d)
	}
	// Andere instellingen bewaren laat Bluetooth staan.
	if got := do("PUT", "/api/device/abc", `{"name":"Nieuw","enabled":true,"items":[]}`); got != 204 {
		t.Fatal(got)
	}
	if d := saved("abc"); d.Bluetooth != testAddr || d.Name != "Nieuw" {
		t.Errorf("%+v", d)
	}
	if got := do("DELETE", "/api/device/abc/bluetooth", ""); got != 204 || saved("abc").Bluetooth != "" || saved("abc").Name != "Nieuw" {
		t.Errorf("loskoppelen: %d %+v", got, saved("abc"))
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
		t.Errorf("zonder Bluetooth: %d", got)
	}
	opened := ""
	a.opener.url = func(u string) error { opened = u; return nil }
	a.bt.radio, _, _ = fakeRadio()
	if got := post("/api/bluetooth/settings"); got != 204 || opened != "test:bluetooth" {
		t.Errorf("%d %q", got, opened)
	}
	a.bt.radio.paired = func() ([]btDevice, error) { return nil, errNoAccess }
	if b := ask(h, "GET", "localhost:8790", "/api/bluetooth", "").Body.String(); !strings.Contains(b, `"devices":[]`) || !strings.Contains(b, btAdvice(errNoAccess)[:20]) {
		t.Error("zonder toestemming:", b)
	}
	// Installeren kan alleen op een toestel dat aan de kabel hangt.
	if err := a.phones.installApp(context.Background(), "abc", []byte("x")); err != errNoCable {
		t.Error(err)
	}
}
