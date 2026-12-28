package main

import (
	"os"
	"path/filepath"
)

const maxLog = 1 << 20

// openLog appends to log.txt. If the file is too big, it is kept once more as log.1.txt.
func openLog(dir string) (*os.File, error) {
	p := filepath.Join(dir, "log.txt")
	if s, err := os.Stat(p); err == nil && s.Size() > maxLog {
		os.Rename(p, filepath.Join(dir, "log.1.txt")) // if this fails, the file just keeps growing
	}
	return os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
}
