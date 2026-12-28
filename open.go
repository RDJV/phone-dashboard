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

// Vanaf de telefoon kun je een sessie openen in het programma waarin hij draait. De telefoon
// stuurt alleen een sessie-id; map en link komen altijd van deze computer.

const (
	appVSCode = "vscode"
	appClaude = "claude"
)

var reSession = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// appOf vertaalt het veld entrypoint. Een sessie in een terminal heeft geen link, dus die geeft "".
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
	return "claude://resume?session=" + id // niet gedocumenteerd; kan met een update veranderen
}

type opener struct {
	mu   sync.Mutex
	next time.Time

	folder func(ctx context.Context, dir string) // haalt het VS Code-venster met deze map naar voren
	url    func(string) error
}

// open geeft false als er net al iets geopend is, zodat vaker tikken geen reeks vensters geeft.
func (o *opener) open(ctx context.Context, app, id, dir string) (bool, error) {
	if !o.mu.TryLock() {
		return false, nil
	}
	defer o.mu.Unlock()
	if time.Now().Before(o.next) {
		return false, nil
	}
	defer func() { o.next = time.Now().Add(time.Second) }()
	// VS Code geeft een link aan het laatst actieve venster. Dat moet dus eerst het juiste zijn.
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
		http.Error(w, "onbekende sessie", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 6*time.Second)
	defer cancel()
	done, err := a.opener.open(ctx, app, id, dir)
	switch {
	case err != nil:
		log.Printf("sessie openen in %s: %v", app, err)
		http.Error(w, "openen mislukt", http.StatusInternalServerError)
	case !done:
		http.Error(w, "te snel", http.StatusTooManyRequests)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
