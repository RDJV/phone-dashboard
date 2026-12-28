// Licenses verzamelt de licenties van alle pakketten die in de programma's terechtkomen, plus die van
// Go zelf. Draai dit na het toevoegen of bijwerken van een pakket; een test merkt het als dat nodig is.
//
//	go run ./tools/licenses
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const output = "THIRD-PARTY-LICENSES.txt"

// De systemen waarvoor build.sh bouwt.
var targets = []string{"windows/amd64", "darwin/arm64", "linux/amd64", "linux/arm64"}

var reLicense = regexp.MustCompile(`(?i)^(licen[sc]e|copying|notice)(\.(txt|md))?$`)

func main() {
	log.SetFlags(0)
	b, err := collect(".")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(output, b, 0o644); err != nil {
		log.Fatal(err)
	}
}

// collect maakt de tekst voor het project in root. Pakketten met precies dezelfde licentie staan bij elkaar.
func collect(root string) ([]byte, error) {
	names := map[string]map[string]bool{} // licentietekst -> pakketten
	add := func(name, file string) error {
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		text := strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
		if names[text] == nil {
			names[text] = map[string]bool{}
		}
		names[text][name] = true
		return nil
	}

	goroot, err := run(root, "", "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	if err := add("Go", filepath.Join(strings.TrimSpace(goroot), "LICENSE")); err != nil {
		return nil, err
	}
	for _, target := range targets {
		out, err := run(root, target, "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Dir}}\t{{$.Dir}}{{end}}{{end}}", ".")
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			f := strings.Split(strings.TrimSpace(line), "\t")
			if len(f) != 3 {
				continue
			}
			// Een map in een pakket kan een eigen licentie hebben, dus zoek van binnen naar buiten.
			found := false
			for dir := f[2]; ; dir = filepath.Dir(dir) {
				files, err := os.ReadDir(dir)
				if err != nil {
					return nil, err
				}
				for _, file := range files {
					if file.IsDir() || !reLicense.MatchString(file.Name()) {
						continue
					}
					found = true
					if err := add(f[0], filepath.Join(dir, file.Name())); err != nil {
						return nil, err
					}
				}
				if dir == f[1] || len(dir) <= len(f[1]) {
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("%s heeft geen licentie", f[0])
			}
		}
	}

	var parts []string
	for text, set := range names {
		var list []string
		for n := range set {
			list = append(list, n)
		}
		sort.Strings(list)
		parts = append(parts, strings.Join(list, "\n")+"\n\n"+text+"\n")
	}
	sort.Strings(parts)
	line := strings.Repeat("-", 78) + "\n"
	return []byte("This program contains the software below, under these licences.\n\n" + line + strings.Join(parts, "\n"+line)), nil
}

func run(dir, target string, args ...string) (string, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	if goos, arch, ok := strings.Cut(target, "/"); ok {
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED=0")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %w\n%s", args[0], err, stderr.String())
	}
	return string(out), nil
}
