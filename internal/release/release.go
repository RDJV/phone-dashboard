// Package release bevat de handtekening op een release. Het programma controleert die voor het zichzelf
// bijwerkt; tools/sign zet hem.
package release

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

// message bevat ook de versie. Anders kan iemand die op GitHub kan publiceren een oude release met een
// bekend lek als nieuwe versie aanbieden.
func message(version string, sums []byte) []byte {
	return append([]byte("phone-dashboard release "+version+"\n"), sums...)
}

// Sign ondertekent de inhoud van SHA256SUMS voor een versie.
func Sign(key ed25519.PrivateKey, version string, sums []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, message(version, sums))) + "\n")
}

// Verify controleert de handtekening met de publieke sleutel uit update.pub.
func Verify(pub, version string, sums, sig []byte) error {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pub))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("de publieke sleutel is ongeldig")
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || strings.ContainsAny(version, "\r\n") || !ed25519.Verify(key, message(version, sums), s) {
		return errors.New("de handtekening klopt niet")
	}
	return nil
}
