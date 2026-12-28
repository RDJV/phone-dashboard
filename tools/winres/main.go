// Winres maakt het bestand waarmee "go build" de naam, versie en het logo in de Windows-exe zet.
// Taakbeheer en de Verkenner tonen die. Zonder dit bestand bouwt de app ook, maar dan zonder logo.
//
//	go run ./tools/winres rsrc_windows_amd64.syso
package main

import (
	"bytes"
	"io"
	"log"
	"os"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

const appName = "Telefoon-dashboard"

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("gebruik: winres <uit.syso>")
	}
	v, err := os.ReadFile("VERSION")
	if err != nil {
		log.Fatal(err)
	}
	ico, err := os.ReadFile("logo/telefoon-dashboard.ico")
	if err != nil {
		log.Fatal(err)
	}
	var b bytes.Buffer
	if err := write(&b, ico, strings.TrimSpace(string(v))); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(os.Args[1], b.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
}

func write(w io.Writer, ico []byte, v string) error {
	icon, err := winres.LoadICO(bytes.NewReader(ico))
	if err != nil {
		return err
	}
	rs := winres.ResourceSet{}
	if err := rs.SetIcon(winres.Name("APP"), icon); err != nil { // venster_windows.go zoekt "APP"
		return err
	}
	vi := version.Info{}
	vi.SetFileVersion(v)
	vi.SetProductVersion(v)
	for _, x := range [][2]string{
		{version.FileDescription, appName}, // de naam in Taakbeheer
		{version.ProductName, appName},
		{version.InternalName, "telefoon-dashboard"},
		{version.OriginalFilename, "telefoon-dashboard.exe"},
	} {
		if err := vi.Set(version.LangDefault, x[0], x[1]); err != nil {
			return err
		}
	}
	rs.SetVersionInfo(vi)
	return rs.WriteObject(w, winres.ArchAMD64)
}
