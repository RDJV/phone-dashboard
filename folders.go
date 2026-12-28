package main

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	appTitle    = "Phone Dashboard" // the same name in every language
	programName = "phone-dashboard"
	oldName     = "telefoon-dashboard" // up to and including 0.13.0
)

// appDir returns the app's own folder in base. A folder with the old name moves along, so that the
// settings stay. If that fails, for example because a file is still open, the app keeps using the
// old folder until it works at a later start.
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

// isOurs recognises the answer of a copy that is already running, also of a version with the old name.
func isOurs(ping string) bool {
	return strings.HasPrefix(ping, programName+" ") || strings.HasPrefix(ping, oldName+" ")
}
