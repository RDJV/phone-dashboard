package release

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func TestVerify(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	other, _, _ := ed25519.GenerateKey(nil)
	p, sums := base64.StdEncoding.EncodeToString(pub), []byte("abc  phone-dashboard.exe\n")
	sig := Sign(key, "1.2.3", sums)
	if err := Verify(p+"\n", "1.2.3", sums, sig); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"andere versie":       Verify(p, "1.2.4", sums, sig),
		"andere bestanden":    Verify(p, "1.2.3", []byte("abd  phone-dashboard.exe\n"), sig),
		"andere sleutel":      Verify(base64.StdEncoding.EncodeToString(other), "1.2.3", sums, sig),
		"geen handtekening":   Verify(p, "1.2.3", sums, nil),
		"onzin":               Verify(p, "1.2.3", sums, []byte("<html>")),
		"geen publieke deel":  Verify("", "1.2.3", sums, sig),
		"publieke deel stuk":  Verify("AAAA", "1.2.3", sums, sig),
		"versie in bestanden": Verify(p, "1.2.3\nabc  phone-dashboard.exe", nil, sig),
	} {
		if err == nil {
			t.Error(name, "wordt geaccepteerd")
		}
	}
}
