// Package release holds the signature on a release. The program checks it before it updates itself;
// tools/sign makes it.
package release

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

// message also contains the version. Otherwise someone who can publish on GitHub could offer an old
// release with a known vulnerability as a new version.
func message(version string, sums []byte) []byte {
	return append([]byte("phone-dashboard release "+version+"\n"), sums...)
}

// Sign signs the contents of SHA256SUMS for a version.
func Sign(key ed25519.PrivateKey, version string, sums []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, message(version, sums))) + "\n")
}

// Verify checks the signature with the public key from update.pub.
func Verify(pub, version string, sums, sig []byte) error {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pub))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("the public key is not valid")
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || strings.ContainsAny(version, "\r\n") || !ed25519.Verify(key, message(version, sums), s) {
		return errors.New("the signature is not right")
	}
	return nil
}
