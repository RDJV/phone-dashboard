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
		"other version":      Verify(p, "1.2.4", sums, sig),
		"other files":        Verify(p, "1.2.3", []byte("abd  phone-dashboard.exe\n"), sig),
		"other key":          Verify(base64.StdEncoding.EncodeToString(other), "1.2.3", sums, sig),
		"no signature":       Verify(p, "1.2.3", sums, nil),
		"nonsense":           Verify(p, "1.2.3", sums, []byte("<html>")),
		"no public part":     Verify("", "1.2.3", sums, sig),
		"broken public part": Verify("AAAA", "1.2.3", sums, sig),
		"version in files":   Verify(p, "1.2.3\nabc  phone-dashboard.exe", nil, sig),
	} {
		if err == nil {
			t.Error(name, "is accepted")
		}
	}
}
