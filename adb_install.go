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

// adbFiles is everything adb needs; we leave out the rest of the package.
var adbFiles = []string{"adb.exe", "AdbWinApi.dll", "AdbWinUsbApi.dll", "NOTICE.txt"}

// adbInstaller fetches adb from Google, so that the user does not have to install it.
type adbInstaller struct {
	url, sum string // fixed version with checksum; empty = not available on this system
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

// start installs in the background; a second click does nothing.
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
			log.Printf("adb installed in %s", a.dir)
			a.done()
		} else {
			log.Printf("installing adb: %v", err)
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
		return fmt.Errorf(tr("download failed: %w"), err)
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != a.sum {
		return errors.New(tr("the downloaded file is not the expected one and was not used"))
	}
	if err := unpackADB(b, a.dir); err != nil {
		return fmt.Errorf(tr("unpacking failed: %w"), err)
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

// unpackADB unpacks next to the target folder first, so that there is never half an adb.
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
