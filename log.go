package main

import (
	"os"
	"path/filepath"
)

const maxLog = 1 << 20

// openLog vult log.txt aan. Is het bestand te groot, dan blijft het nog een keer bewaard als log.1.txt.
func openLog(dir string) (*os.File, error) {
	p := filepath.Join(dir, "log.txt")
	if s, err := os.Stat(p); err == nil && s.Size() > maxLog {
		os.Rename(p, filepath.Join(dir, "log.1.txt")) // lukt het niet, dan groeit het bestand door
	}
	return os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
}
