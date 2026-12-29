package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// phoneSays asks for the screen, with a token as the app does after scanning.
func phoneSays(t *testing.T, c net.Conn, token string) int {
	t.Helper()
	head := "GET /stats/bluetooth HTTP/1.1\r\nHost: localhost:8765\r\n"
	if token != "" {
		head += "X-Pair: " + token + "\r\n"
	}
	if _, err := io.WriteString(c, head+"\r\n"); err != nil {
		return 0
	}
	r, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		return 0 // the connection closes right after linking
	}
	io.Copy(io.Discard, r.Body)
	return r.StatusCode
}

func pairApp(t *testing.T, paired ...string) (a *App, calls chan net.Conn, id string) {
	t.Helper()
	radio, calls, _ := fakeRadio(paired...)
	radio.self = func() (uint64, error) { return 0xC0FFEE0000AA, nil }
	a = btApp(t, radio, noUSB)
	id, err := a.cfg.add()
	if err != nil {
		t.Fatal(err)
	}
	return a, calls, id
}

func tokenFor(t *testing.T, a *App, id string) string {
	t.Helper()
	link, err := a.bt.newCode(id)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`^https://github\.com/RDJV/phone-dashboard/releases/latest#C0FFEE0000AA-([A-Z2-7]{12})$`).FindStringSubmatch(link)
	if m == nil {
		t.Fatal(link)
	}
	return m[1]
}

func TestAddPhone(t *testing.T) {
	a, config, _ := localApp(t)
	h := newServer(a.settingsRoutes()).Handler
	var ids []string
	for range 2 {
		var got struct{ ID string }
		w := ask(h, "POST", "localhost:8790", "/api/device", "1")
		if json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || got.ID == "" {
			t.Fatal(w.Code, w.Body)
		}
		ids = append(ids, got.ID)
	}
	cfg, err := loadConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	one, _ := cfg.get(ids[0])
	two, _ := cfg.get(ids[1])
	if one.Name != "Phone" || two.Name != "Phone 2" || one.Serial == two.Serial || one.Items != nil {
		t.Errorf("%+v %+v", one, two)
	}
	// It has a screen for the preview, and can be set up like any other phone.
	if w := ask(newServer(a.displayRoutes()).Handler, "GET", "localhost:8765", "/stats/"+ids[0], ""); w.Code != 200 {
		t.Error("preview:", w.Code)
	}
	r := httptest.NewRequest("PUT", "http://localhost:8790/api/device/"+ids[0], strings.NewReader(`{"name":"Desk","items":[]}`))
	r.Header.Set("X-Dashboard", "1")
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, r); w.Code != 204 {
		t.Error("saving:", w.Code)
	}
	for _, d := range a.devices(nil) {
		if want := d.ID != "abc"; d.Added != want {
			t.Errorf("%s: added %v", d.Name, d.Added)
		}
		if d.ID == ids[0] && (d.Name != "Desk" || d.State != "away") {
			t.Errorf("%+v", d)
		}
	}
}

// A phone that is already linked scans the code and moves to the new screen.
func TestCodeMovesPhone(t *testing.T) {
	a, calls, id := pairApp(t, testAddr)
	c := pickUp(t, calls)
	token := tokenFor(t, a, id)
	if code := phoneSays(t, c, "AAAAAAAAAAAA"); code != 200 {
		t.Error("a wrong token should change nothing:", code)
	}
	if code := phoneSays(t, c, token); code == 200 {
		t.Error("the screen of the old phone, after scanning")
	}
	c = pickUp(t, calls)
	if code := phoneSays(t, c, token); code != 200 { // the app sends it until the screen is there
		t.Error("after linking:", code)
	}
	d, _ := a.cfg.get(id)
	old, _ := a.cfg.get("abc")
	if d.Bluetooth != testAddr || !d.Enabled || old.Bluetooth != "" || a.bt.pairing() != "" {
		t.Errorf("%+v %+v", d, old)
	}
}

// While a code is on the screen the computer also calls other paired phones. They get nothing without the token.
func TestStrangersGetNothing(t *testing.T) {
	const stranger = "C0:FF:EE:00:00:02"
	a, calls, id := pairApp(t, stranger)
	select {
	case <-calls:
		t.Fatal("calls a phone that nobody chose")
	case <-time.After(30 * time.Millisecond):
	}
	token := tokenFor(t, a, id)
	c := pickUp(t, calls)
	for _, wrong := range []string{"", "AAAAAAAAAAAA", token[:11], strings.ToLower(token)} {
		if code := phoneSays(t, c, wrong); code != http.StatusServiceUnavailable {
			t.Errorf("token %q: %d", wrong, code)
		}
	}
	// Closing the code hangs up.
	a.bt.dropCode(id)
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Error("after closing the code:", err)
	}
	if a.bt.redeem(token, stranger) || a.bt.redeem("", stranger) {
		t.Error("a closed code still works")
	}
	token = tokenFor(t, a, id)
	phoneSays(t, pickUp(t, calls), token)
	if d, _ := a.cfg.get(id); d.Bluetooth != stranger {
		t.Errorf("%+v", d)
	}
	if a.bt.redeem(token, testAddr) {
		t.Error("the code works twice")
	}
}

func TestCodeEnds(t *testing.T) {
	a, _, id := pairApp(t)
	first := tokenFor(t, a, id)
	second := tokenFor(t, a, id)
	if a.bt.redeem(first, testAddr) {
		t.Error("the previous code still works")
	}
	a.bt.mu.Lock()
	a.bt.code.until = time.Now().Add(-time.Second)
	a.bt.mu.Unlock()
	if a.bt.pairing() != "" || a.bt.redeem(second, testAddr) {
		t.Error("an expired code still works")
	}
	token := tokenFor(t, a, id)
	a.cfg.remove(id)
	if _, ok := a.cfg.get(id); a.bt.redeem(token, testAddr) || ok {
		t.Error("a removed phone came back")
	}
}

func TestShowCode(t *testing.T) {
	a, _, _ := localApp(t)
	h := newServer(a.settingsRoutes()).Handler
	post := func(id string) (int, string) {
		w := ask(h, "POST", "localhost:8790", "/api/device/"+id+"/code", "1")
		return w.Code, w.Body.String()
	}
	if code, _ := post("abc"); code != http.StatusNotImplemented {
		t.Error("without Bluetooth:", code)
	}
	a.bt.radio, _, _ = fakeRadio()
	if code, _ := post("abc"); code != http.StatusNotImplemented {
		t.Error("without an address:", code)
	}
	a.bt.radio.self = func() (uint64, error) { return 0, errRadioOff }
	if code, s := post("abc"); code != http.StatusConflict || !strings.Contains(s, "Turn on Bluetooth") {
		t.Error("with Bluetooth off:", code, s)
	}
	a.bt.radio.self = func() (uint64, error) { return 0xC0FFEE0000AA, nil }
	if code, _ := post("gone"); code != http.StatusNotFound {
		t.Error("unknown phone:", code)
	}
	code, body := post("abc")
	var got struct{ Image string }
	json.Unmarshal([]byte(body), &got)
	png, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(got.Image, "data:image/png;base64,"))
	if code != 200 || err != nil || !strings.HasPrefix(string(png), "\x89PNG") || a.bt.pairing() != "abc" {
		t.Error(code, err, a.bt.pairing())
	}
	if ask(h, "DELETE", "localhost:8790", "/api/device/abc/code", "1"); a.bt.pairing() != "" {
		t.Error("the code is still valid after closing")
	}
}
