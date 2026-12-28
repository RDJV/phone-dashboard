// Pack maakt een zip of tar.gz van een map, met vaste rechten en tijden. Zo geeft dezelfde code
// overal hetzelfde archief, ook op Windows, waar bestanden geen uitvoerrecht kennen.
//
//	go run ./tools/pack uit.zip map
//	go run ./tools/pack uit.tar.gz map
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("gebruik: pack <uit.zip|uit.tar.gz> <map>")
	}
	sec, _ := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64)
	if sec == 0 {
		sec = time.Now().Unix()
	}
	var b bytes.Buffer
	if err := pack(&b, os.Args[1], os.Args[2], time.Unix(sec, 0).UTC()); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], b.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}

// mode geeft programma's en scripts uitvoerrecht, op basis van hun inhoud.
func mode(b []byte) fs.FileMode {
	for _, magic := range []string{"#!", "\x7fELF", "\xcf\xfa\xed\xfe"} {
		if bytes.HasPrefix(b, []byte(magic)) {
			return 0o755
		}
	}
	return 0o644
}

func pack(w io.Writer, name, dir string, at time.Time) error {
	add, done := tarWriter(w, at)
	if strings.HasSuffix(name, ".zip") {
		add, done = zipWriter(w, at)
	}
	parent := filepath.Dir(filepath.Clean(dir))
	// WalkDir gaat op alfabet, dus de volgorde ligt vast.
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(parent, p)
		if err != nil {
			return err
		}
		return add(filepath.ToSlash(rel), b)
	})
	if err != nil {
		return err
	}
	return done()
}

type addFunc func(name string, b []byte) error

func zipWriter(w io.Writer, at time.Time) (addFunc, func() error) {
	z := zip.NewWriter(w)
	return func(name string, b []byte) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at}
		h.SetMode(mode(b))
		f, err := z.CreateHeader(h)
		if err == nil {
			_, err = f.Write(b)
		}
		return err
	}, z.Close
}

func tarWriter(w io.Writer, at time.Time) (addFunc, func() error) {
	g := gzip.NewWriter(w)
	t := tar.NewWriter(g)
	return func(name string, b []byte) error {
			err := t.WriteHeader(&tar.Header{Name: name, Mode: int64(mode(b)), Size: int64(len(b)), ModTime: at, Typeflag: tar.TypeReg})
			if err == nil {
				_, err = t.Write(b)
			}
			return err
		}, func() error {
			if err := t.Close(); err != nil {
				return err
			}
			return g.Close()
		}
}
