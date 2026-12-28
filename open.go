package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// From the phone you can open a session in the program it runs in. The phone only sends a
// session id; the folder and the link always come from this computer.

const (
	appVSCode = "vscode"
	appClaude = "claude"
)

var reSession = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// appOf translates the entrypoint field. A session in a terminal has no link, so that returns "".
func appOf(entrypoint string) string {
	switch {
	case entrypoint == "claude-vscode":
		return appVSCode
	case strings.HasPrefix(entrypoint, "claude-desktop"):
		return appClaude
	}
	return ""
}

func sessionURL(app, id string) string {
	if app == appVSCode {
		return "vscode://anthropic.claude-code/open?session=" + id
	}
	return "claude://resume?session=" + id // not documented; an update may change it
}

type opener struct {
	mu   sync.Mutex
	next time.Time

	folder func(ctx context.Context, dir string) // brings the VS Code window with this folder to the front
	url    func(string) error
}

// open returns false if something was opened just now, so that repeated taps do not open a row of windows.
func (o *opener) open(ctx context.Context, app, id, dir string) (bool, error) {
	if !o.mu.TryLock() {
		return false, nil
	}
	defer o.mu.Unlock()
	if time.Now().Before(o.next) {
		return false, nil
	}
	defer func() { o.next = time.Now().Add(time.Second) }()
	// VS Code gives a link to the window that was active last. So that has to be the right one first.
	if app == appVSCode {
		if s, err := os.Stat(dir); err == nil && s.IsDir() {
			o.folder(ctx, dir)
		}
	}
	return true, o.url(sessionURL(app, id))
}

func (a *App) openSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("session")
	app, dir, ok := a.sampler.claude.openable(id)
	if !ok {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 6*time.Second)
	defer cancel()
	done, err := a.opener.open(ctx, app, id, dir)
	switch {
	case err != nil:
		log.Printf("opening the session in %s: %v", app, err)
		http.Error(w, "could not open", http.StatusInternalServerError)
	case !done:
		http.Error(w, "too fast", http.StatusTooManyRequests)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
