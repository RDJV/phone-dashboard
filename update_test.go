package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"phone-dashboard/internal/release"
)

// fakeRelease is een GitHub met een release; files kan een test nog aanpassen.
func fakeRelease(t *testing.T, signed, offered string) (u *updater, files map[string]string, asked *[]string) {
	pub, key, _ := ed25519.GenerateKey(nil)
	exe := "nieuw programma"
	sums := fmt.Sprintf("%x  phone-dashboard.exe\n%x  iets-anders\n", sha256.Sum256([]byte(exe)), sha256.Sum256(nil))
	files = map[string]string{
		"SHA256SUMS":          sums,
		"SHA256SUMS.sig":      string(release.Sign(key, signed, []byte(sums))),
		"phone-dashboard.exe": exe,
	}
	asked = new([]string)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.Path)
		if r.URL.Path == "/releases/latest" {
			http.Redirect(w, r, "/releases/tag/v"+offered, http.StatusFound)
			return
		}
		name, ok := strings.CutPrefix(r.URL.Path, "/releases/download/v"+offered+"/")
		if b, has := files[name]; ok && has {
			w.Write([]byte(b))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(s.Close)
	target := filepath.Join(t.TempDir(), "phone-dashboard.exe")
	if err := os.WriteFile(target, []byte("oud programma"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &updater{url: s.URL + "/releases", key: base64.StdEncoding.EncodeToString(pub), current: "1.9.0", file: "phone-dashboard.exe", target: target,
		auto: func() bool { return true }, probe: func(string) (string, error) { return offered, nil }}, files, asked
}

func TestUpdateOnlyOffersSignedNewer(t *testing.T) {
	for _, c := range []struct {
		name, signed, offered string
		break_                func(map[string]string)
		want                  string
		fails                 bool
	}{
		{"nieuwer", "1.10.0", "1.10.0", nil, "1.10.0", false},
		{"dezelfde", "1.9.0", "1.9.0", nil, "", false},
		{"ouder", "1.8.9", "1.8.9", nil, "", false},
		{"nog niet ondertekend", "1.10.0", "1.10.0", func(f map[string]string) { delete(f, "SHA256SUMS.sig") }, "", false},
		{"oude release als nieuwe", "1.8.9", "1.10.0", nil, "", true},
		{"andere controlesommen", "1.10.0", "1.10.0", func(f map[string]string) { f["SHA256SUMS"] = strings.Repeat("a", 64) + "  phone-dashboard.exe\n" }, "", true},
		{"zonder controlesommen", "1.10.0", "1.10.0", func(f map[string]string) { delete(f, "SHA256SUMS") }, "", true},
	} {
		u, files, _ := fakeRelease(t, c.signed, c.offered)
		if c.break_ != nil {
			c.break_(files)
		}
		err := u.check(context.Background())
		if v := u.status(); v.Latest != c.want || (err != nil) != c.fails || v.Checked == c.fails {
			t.Errorf("%s: %+v, %v", c.name, v, err)
		}
	}
	// Zonder nieuwere versie vraagt het programma maar een ding.
	u, _, asked := fakeRelease(t, "1.9.0", "1.9.0")
	u.check(context.Background())
	if len(*asked) != 1 {
		t.Error("vroeg op:", *asked)
	}
}

func TestUpdateInstall(t *testing.T) {
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	u, _, _ := fakeRelease(t, "1.10.0", "1.10.0")
	if err := u.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := u.install(u.latest, u.sum); err != nil {
		t.Fatal(err)
	}
	if read(u.target) != "nieuw programma" || read(u.oldPath()) != "oud programma" {
		t.Errorf("nu %q, bewaard %q", read(u.target), read(u.oldPath()))
	}

	for name, spoil := range map[string]func(*updater, map[string]string){
		"ander bestand": func(_ *updater, f map[string]string) { f["phone-dashboard.exe"] = "kwaadaardig" },
		"bestand weg":   func(_ *updater, f map[string]string) { delete(f, "phone-dashboard.exe") },
		"start niet": func(u *updater, _ map[string]string) {
			u.probe = func(string) (string, error) { return "", errors.New("kapot") }
		},
		"meldt andere versie": func(u *updater, _ map[string]string) { u.probe = func(string) (string, error) { return "1.9.0", nil } },
	} {
		u, files, _ := fakeRelease(t, "1.10.0", "1.10.0")
		if err := u.check(context.Background()); err != nil {
			t.Fatal(err)
		}
		spoil(u, files)
		if err := u.install(u.latest, u.sum); err == nil {
			t.Error(name, "wordt geinstalleerd")
		}
		if _, err := os.Stat(u.stage()); read(u.target) != "oud programma" || err == nil {
			t.Errorf("%s: %q, werkmap blijft: %v", name, read(u.target), err == nil)
		}
	}
}

func TestUpdateTarget(t *testing.T) {
	for _, c := range []struct{ goos, exe, file, target string }{
		{"windows", "/x/pd.exe", "phone-dashboard.exe", "/x/pd.exe"},
		{"darwin", "/Applications/Phone Dashboard.app/Contents/MacOS/phone-dashboard", "phone-dashboard-mac.zip", "/Applications/Phone Dashboard.app"},
		{"darwin", "/private/var/folders/x/AppTranslocation/A/d/Phone Dashboard.app/Contents/MacOS/phone-dashboard", "phone-dashboard-mac.zip", ""},
		{"darwin", "/usr/local/bin/phone-dashboard", "phone-dashboard-mac.zip", ""},
		{"linux", "/usr/local/bin/phone-dashboard", "", ""},
	} {
		if file, target := updateTarget(c.goos, filepath.FromSlash(c.exe)); file != c.file || filepath.ToSlash(target) != c.target {
			t.Errorf("%s %s: %q %q", c.goos, c.exe, file, target)
		}
	}
}

func TestUnpackApp(t *testing.T) {
	pack := func(name string) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		h := &zip.FileHeader{Name: name}
		h.SetMode(0o755)
		w, _ := z.CreateHeader(h)
		w.Write([]byte("x"))
		z.Close()
		return b.Bytes()
	}
	dir := filepath.Join(t.TempDir(), "Mijn naam.app")
	if err := unpackApp(pack("Phone Dashboard.app/Contents/MacOS/phone-dashboard"), dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(programIn(dir)); string(b) != "x" {
		t.Error("programma ontbreekt")
	}
	for _, bad := range []string{"Phone Dashboard.app/../../weg", "a//etc/weg"} {
		if unpackApp(pack(bad), dir) == nil {
			t.Error("uitgepakt:", bad)
		}
	}
}

func TestUpdateSwitch(t *testing.T) {
	a, path, _ := localApp(t)
	h := a.settingsRoutes()
	if !a.update.status().Auto {
		t.Error("staat niet aan")
	}
	if c := ask(h, "DELETE", "localhost:8790", "/api/update/auto", "1").Code; c != http.StatusNoContent {
		t.Fatal(c)
	}
	if c, err := loadConfig(path); err != nil || c.updateCheck() || a.update.status().Auto {
		t.Error("uitzetten blijft niet bewaard", err)
	}
	ask(h, "PUT", "localhost:8790", "/api/update/auto", "1")
	if !a.update.status().Auto || len(a.update.kick) != 1 {
		t.Error("aanzetten kijkt niet meteen")
	}
}

func TestAppOutdated(t *testing.T) {
	a, _, _ := localApp(t)
	old := func() bool {
		var s struct{ Devices []deviceView }
		if err := json.Unmarshal(ask(a.settingsRoutes(), "GET", "localhost:8790", "/api/state", "").Body.Bytes(), &s); err != nil || len(s.Devices) != 1 {
			t.Fatal(err, s)
		}
		return s.Devices[0].AppOld
	}
	has := androidApp() != nil // bouwt GitHub de tests, dan ontbreekt de app
	for v, want := range map[string]bool{"": false, "0.16.0": newer(version, "0.16.0"), "0.1.0": true, version: false} {
		a.phones.apps["abc"] = v
		if got := old(); got != (want && has) {
			t.Errorf("app %q: verouderd %v", v, got)
		}
	}
	// Via Bluetooth stuurt de app zijn versie mee; een oude app doet dat niet.
	a.bt.set("abc", true, "")
	for header, want := range map[string]bool{"": true, "<x>": true, version: false} {
		r := httptest.NewRequest("GET", "/stats/abc", nil)
		r.Header.Set("X-App-Version", header)
		a.bt.noteApp("abc", http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), r)
		if got := old(); got != (want && has) {
			t.Errorf("via Bluetooth %q: verouderd %v", header, got)
		}
	}
	if m := reAppVersion.FindStringSubmatch("  Package [x]\r\n    versionCode=16000 minSdk=21\r\n    versionName=0.16.0\r\n"); m == nil || m[1] != "0.16.0" {
		t.Error("versie niet gevonden:", m)
	}
}
