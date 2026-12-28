// Sign puts the signature on a release; scripts/sign-release.sh calls it.
//
//	go run ./tools/sign -new <key file>             makes a key and puts the public part in update.pub
//	go run ./tools/sign <key file> <version> <dir>  signs SHA256SUMS in that folder
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"log"
	"os"
	"path/filepath"
	"strings"

	"phone-dashboard/internal/release"
)

func main() {
	log.SetFlags(0)
	var err error
	switch a := os.Args[1:]; {
	case len(a) == 2 && a[0] == "-new":
		err = create(a[1], "update.pub")
	case len(a) == 3:
		err = sign(a[0], "update.pub", a[1], a[2])
	default:
		log.Fatal("usage: sign -new <key file> | sign <key file> <version> <dir>")
	}
	if err != nil {
		log.Fatal(err)
	}
}

func create(keyFile, pubFile string) error {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err
	}
	// O_EXCL: overwriting an existing key would mean that nobody can update any more.
	f, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(key.Seed()) + "\n"); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.WriteFile(pubFile, []byte(base64.StdEncoding.EncodeToString(pub)+"\n"), 0o644)
}

func sign(keyFile, pubFile, version, dir string) error {
	b, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(seed) != ed25519.SeedSize {
		log.Fatal("the key file is not valid")
	}
	sums, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return err
	}
	sig := release.Sign(ed25519.NewKeyFromSeed(seed), version, sums)
	// Check with the key that is in the programs; another key would not work anywhere.
	pub, err := os.ReadFile(pubFile)
	if err != nil {
		return err
	}
	if err := release.Verify(string(pub), version, sums, sig); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "SHA256SUMS.sig"), sig, 0o644)
}
