package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"rsc.io/qr"
)

// A phone can be set up before it is there: the user adds it by hand. A QR code then links a real phone to
// it. The code holds the Bluetooth address of this computer and a token. The app starts the pairing with that
// address, and sends the token as soon as the computer connects. So the computer knows which phone it is.

const (
	addedSerial = "added-" // start of the serial number of a phone that was added by hand
	pairTime    = 5 * time.Minute
	// The camera of a phone without the app opens the page to download it. What follows the # is only for the
	// app; a browser does not send it. The app reads this too, see PairCode.java.
	pairLink = "https://github.com/RDJV/phone-dashboard/releases/latest#"
	// strange is the start of the id of a paired phone that is not linked to a screen.
	strange = "?"
)

type pairCode struct {
	id, token string
	until     time.Time
}

// add makes a phone that is not connected yet.
func (c *Config) add() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	taken := map[string]bool{}
	for _, d := range c.Devices {
		taken[d.Name] = true
	}
	name := tr("Phone")
	for i := 2; taken[name]; i++ {
		name = fmt.Sprint(tr("Phone"), " ", i)
	}
	serial := addedSerial + rand.Text()
	id := phoneID(serial)
	c.Devices[id] = &DeviceConfig{Serial: serial, Name: name}
	return id, c.save()
}

func (b *Bluetooth) canPair() bool { return b.radio != nil && b.radio.self != nil }

// newCode makes a code for a phone in the settings; the previous code no longer works.
func (b *Bluetooth) newCode(id string) (link string, err error) {
	self, err := b.radio.self()
	if err != nil {
		return "", err
	}
	c := pairCode{id: id, token: rand.Text()[:12], until: time.Now().Add(pairTime)}
	b.mu.Lock()
	b.code = c
	b.mu.Unlock()
	b.refresh()
	return pairLink + strings.ReplaceAll(formatBTAddr(self), ":", "") + "-" + c.token, nil
}

func (b *Bluetooth) dropCode(id string) {
	b.mu.Lock()
	if b.code.id == id {
		b.code = pairCode{}
	}
	b.mu.Unlock()
	b.refresh()
}

// pairing returns the phone that a code is valid for now, or nothing.
func (b *Bluetooth) pairing() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if time.Now().After(b.code.until) {
		b.code = pairCode{}
	}
	return b.code.id
}

// strangers returns the paired phones that are not called yet. One of them can be the phone that scans the code.
func (b *Bluetooth) strangers(called map[string]string) map[string]string {
	ds, err := b.radio.paired()
	if err != nil {
		return nil
	}
	busy, out := map[string]bool{}, map[string]string{}
	for _, addr := range called {
		busy[addr] = true
	}
	for _, d := range ds {
		if !busy[d.Addr] {
			out[strange+d.Addr] = d.Addr
		}
	}
	return out
}

// redeem links the phone at addr if it sent the right token. A code works once.
func (b *Bluetooth) redeem(token, addr string) bool {
	id := b.pairing()
	b.mu.Lock()
	ok := id != "" && b.code.id == id && subtle.ConstantTimeCompare([]byte(token), []byte(b.code.token)) == 1
	if ok {
		b.code = pairCode{}
	}
	b.mu.Unlock()
	if !ok {
		return false
	}
	if _, known := b.cfg.get(id); !known { // removed in the meantime
		return false
	}
	if err := b.cfg.linkBluetooth(id, addr, DeviceConfig{}); err != nil {
		log.Printf("Bluetooth: linking %s: %v", addr, err)
		return false
	}
	log.Printf("Bluetooth: %s scanned the code", addr)
	b.refresh()
	return true
}

// claim watches for the token. A phone that is not linked to a screen gets nothing else. After linking, the
// computer connects again, now for the right screen.
func (b *Bluetooth) claim(id, addr string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t := r.Header.Get("X-Pair"); t != "" && b.redeem(t, addr) || strings.HasPrefix(id, strange) {
			http.Error(w, "not linked", http.StatusServiceUnavailable)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (a *App) addPhone(w http.ResponseWriter, _ *http.Request) {
	id, err := a.cfg.add()
	if err != nil {
		http.Error(w, tr("saving failed: ")+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

// showCode returns the QR code as a picture for the settings page.
func (a *App) showCode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := a.cfg.get(id); !ok {
		http.Error(w, tr("unknown phone"), http.StatusNotFound)
		return
	}
	if !a.bt.canPair() {
		http.Error(w, "no Bluetooth", http.StatusNotImplemented)
		return
	}
	link, err := a.bt.newCode(id)
	if errors.Is(err, errRadioOff) {
		http.Error(w, tr("Turn on Bluetooth on this computer first."), http.StatusConflict)
		return
	}
	var code *qr.Code
	if err == nil {
		code, err = qr.Encode(link, qr.M)
	}
	if err != nil {
		log.Printf("QR code: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())})
}

func (a *App) hideCode(w http.ResponseWriter, r *http.Request) {
	a.bt.dropCode(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}
