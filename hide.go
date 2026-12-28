package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"
)

// You can hide a line of the list of sessions from every screen. It comes back when something happens in it.
// Which lines are hidden is only in memory, and is the same for all screens.

// ccLook is what a line shows: its state, and when something last happened in it.
type ccLook struct {
	state string
	at    time.Time
}

// lineKey is a short code for a line, which says nothing about the session or the file.
func lineKey(id string) string {
	h := sha256.Sum256([]byte(id))
	return hex.EncodeToString(h[:8])
}

// staysHidden reports whether a hidden line stays that way now that it shows this. While something is
// working there are new steps all the time, so then it only comes back when it stops or needs you.
func (c *claudeReader) staysHidden(key string, now ccLook) bool {
	was, ok := c.hidden[key]
	switch {
	case !ok:
		return false
	case was.state == "work" && now.state == "done": // a subagent that finishes does not need you
		return true
	case was.state != now.state:
		return false
	}
	return now.state == "work" || !now.at.After(was.at)
}

// hide hides a line, but only if it still shows the state that was on the screen. Otherwise you could hide a
// question that you have not seen.
func (c *claudeReader) hide(key, state string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.live(now)
	look, ok := c.shown[key]
	if ok = ok && look.state == state; ok {
		c.hidden[key] = look
	}
	return ok
}

func (c *claudeReader) showHidden() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hidden = nil
}

func (a *App) hideLine(w http.ResponseWriter, r *http.Request) {
	if !a.sampler.claude.hide(r.PathValue("line"), r.URL.Query().Get("state"), time.Now()) {
		http.Error(w, "the line has changed", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) showHidden(w http.ResponseWriter, _ *http.Request) {
	a.sampler.claude.showHidden()
	w.WriteHeader(http.StatusNoContent)
}
