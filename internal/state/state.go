// Package state records the most recent reading position in a small file, so
// other tools such as the terminal title command can read it without opening
// the app.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/aliefe04/colophon/internal/config"
)

// LastBook is the last book the reader saved a position for.
type LastBook struct {
	BookID       string    `json:"book_id"`
	BookTitle    string    `json:"book_title"`
	Author       string    `json:"author,omitempty"`
	ChapterTitle string    `json:"chapter_title,omitempty"`
	Percent      int       `json:"percent"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Path is the location of the last-book record.
func Path() string {
	return filepath.Join(config.DataDir(), "last.json")
}

// LoadLast reads the last-book record. A missing file is not an error; it
// returns an empty record.
func LoadLast() (LastBook, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return LastBook{}, nil
		}
		return LastBook{}, fmt.Errorf("read last book: %w", err)
	}
	var last LastBook
	if err := json.Unmarshal(data, &last); err != nil {
		return LastBook{}, fmt.Errorf("parse last book: %w", err)
	}
	return last, nil
}

// SaveLast writes the record atomically with mode 0600. The directory is
// created when missing.
func SaveLast(last LastBook) error {
	dir := config.DataDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	last.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	data, err := json.MarshalIndent(last, "", "  ")
	if err != nil {
		return fmt.Errorf("encode last book: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".last-*.json")
	if err != nil {
		return fmt.Errorf("create last book temp: %w", err)
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(0600); err != nil {
		temp.Close()
		return fmt.Errorf("chmod last book temp: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write last book: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close last book: %w", err)
	}
	if err := os.Rename(name, Path()); err != nil {
		return fmt.Errorf("replace last book: %w", err)
	}
	return nil
}
