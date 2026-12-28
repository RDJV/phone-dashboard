package main

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	appTitle    = "Phone Dashboard" // in elke taal dezelfde naam
	programName = "phone-dashboard"
	oldName     = "telefoon-dashboard" // tot en met 0.13.0
)

// appDir geeft de eigen map van de app in base. Een map met de oude naam verhuist mee, zodat de
// instellingen blijven. Lukt dat niet, bijvoorbeeld omdat er nog een bestand open is, dan blijft de
// app de oude map gebruiken tot het bij een volgende start wel lukt.
func appDir(base string) string {
	dir, old := filepath.Join(base, programName), filepath.Join(base, oldName)
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	if _, err := os.Stat(old); err == nil && os.Rename(old, dir) != nil {
		return old
	}
	return dir
}

// isOurs herkent het antwoord van een exemplaar dat al draait, ook van een versie met de oude naam.
func isOurs(ping string) bool {
	return strings.HasPrefix(ping, programName+" ") || strings.HasPrefix(ping, oldName+" ")
}
