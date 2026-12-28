package config

import (
	"os"
	"path/filepath"
)

// DataDir is the directory for reading positions, bookmarks, the library
// index and other state that is not login configuration.
func DataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "colophon")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "share", "colophon")
}
