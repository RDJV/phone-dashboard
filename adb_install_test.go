package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func adbZip(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range names {
		w, err := z.Create("platform-tools/" + n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte("contents of " + n))
	}
	z.Close()
	return b.Bytes()
}

func TestInstallADB(t *testing.T) {
	good := adbZip(t, append([]string{"fastboot.exe"}, adbFiles...)...)
	half := adbZip(t, "adb.exe")
	for _, c := range []struct {
		name   string
		body   []byte
		badSum bool
		code   int
		ok     bool
	}{
		{"good", good, false, 200, true},
		{"wrong checksum", good, true, 200, false},
		{"file missing", half, false, 200, false},
		{"not found", good, false, 404, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.code)
				w.Write(c.body)
			}))
			defer srv.Close()
			h := sha256.Sum256(c.body)
			sum := hex.EncodeToString(h[:])
			if c.badSum {
				sum = hex.EncodeToString(make([]byte, 32))
			}
			dir := filepath.Join(t.TempDir(), "app", "platform-tools")
			err := (&adbInstaller{url: srv.URL, sum: sum, dir: dir}).install()
			if (err == nil) != c.ok {
				t.Fatalf("error: %v", err)
			}
			got, _ := os.ReadDir(dir)
			want := 0
			if c.ok {
				want = len(adbFiles)
			}
			if len(got) != want {
				t.Fatalf("%d files, want %d", len(got), want)
			}
			if _, err := os.Stat(dir + ".new"); err == nil {
				t.Fatal("temporary folder was left behind")
			}
		})
	}
}

func TestSensorTip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	c, err := loadConfig(p)
	if err != nil || c.sensorTipHidden() {
		t.Fatal("the tip should be visible at first", err)
	}
	if err := c.hideSensorTip(); err != nil {
		t.Fatal(err)
	}
	if c, err = loadConfig(p); err != nil || !c.sensorTipHidden() {
		t.Fatal("dismissing it was not saved", err)
	}
}
