package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	os.MkdirAll(filepath.Join(dir, "talen"), 0o755)
	os.WriteFile(filepath.Join(dir, "start"), []byte("#!/bin/sh\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "talen", "de.sh"), []byte("# geen programma\n"), 0o644)
	want := map[string]int64{"app/start": 0o755, "app/talen/de.sh": 0o644}
	at := time.Date(2026, 1, 2, 3, 4, 6, 0, time.UTC)

	for _, name := range []string{"x.zip", "x.tar.gz"} {
		var a, b bytes.Buffer
		if err := pack(&a, name, dir, at); err != nil {
			t.Fatal(err)
		}
		if err := pack(&b, name, dir, at); err != nil || !bytes.Equal(a.Bytes(), b.Bytes()) {
			t.Errorf("%s: twee keer inpakken geeft een ander bestand (%v)", name, err)
		}
		got := map[string]int64{}
		if name == "x.zip" {
			z, err := zip.NewReader(bytes.NewReader(a.Bytes()), int64(a.Len()))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range z.File {
				got[f.Name] = int64(f.Mode().Perm())
			}
		} else {
			g, err := gzip.NewReader(&a)
			if err != nil {
				t.Fatal(err)
			}
			r := tar.NewReader(g)
			for h, err := r.Next(); err != io.EOF; h, err = r.Next() {
				if err != nil {
					t.Fatal(err)
				}
				got[h.Name] = h.Mode
			}
		}
		if len(got) != len(want) {
			t.Errorf("%s: %v", name, got)
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s: %s heeft rechten %o, verwacht %o", name, k, got[k], v)
			}
		}
	}
}
