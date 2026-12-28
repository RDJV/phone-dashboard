package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// adbFiles is alles wat adb nodig heeft; de rest van het pakket laten we weg.
var adbFiles = []string{"adb.exe", "AdbWinApi.dll", "AdbWinUsbApi.dll", "NOTICE.txt"}

// adbInstaller haalt adb bij Google op, zodat je het niet zelf hoeft te installeren.
type adbInstaller struct {
	url, sum string // vaste versie met controlesom; leeg = niet beschikbaar op dit systeem
	dir      string
	done     func()

	mu   sync.Mutex
	busy bool
	err  string
}

func (a *adbInstaller) status() (can, busy bool, err string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.url != "", a.busy, a.err
}

// start installeert op de achtergrond; een tweede klik doet niets.
func (a *adbInstaller) start() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.url == "" || a.busy {
		return
	}
	a.busy, a.err = true, ""
	go func() {
		err := a.install()
		if err == nil {
			log.Printf("adb geïnstalleerd in %s", a.dir)
			a.done()
		} else {
			log.Printf("adb installeren: %v", err)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.busy = false
		if err != nil {
			a.err = err.Error()
		}
	}()
}

func (a *adbInstaller) install() error {
	b, err := a.download()
	if err != nil {
		return fmt.Errorf(tr("downloaden mislukt: %w", "download failed: %w"), err)
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != a.sum {
		return errors.New(tr("het gedownloade bestand klopt niet en is niet gebruikt", "the downloaded file is not the expected one and was not used"))
	}
	if err := unpackADB(b, a.dir); err != nil {
		return fmt.Errorf(tr("uitpakken mislukt: %w", "unpacking failed: %w"), err)
	}
	return nil
}

func (a *adbInstaller) download() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", a.url, nil)
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, errors.New(r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, 64<<20))
}

// unpackADB pakt eerst uit naast de doelmap, zodat er nooit een halve adb staat.
func unpackADB(b []byte, dir string) error {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	tmp := dir + ".new"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	for _, name := range adbFiles {
		in, err := z.Open("platform-tools/" + name)
		if err != nil {
			return err
		}
		data, err := io.ReadAll(in)
		in.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o755); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.Rename(tmp, dir)
}
