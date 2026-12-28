package state

import (
	"os"
	"testing"
	"time"
)

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
}

func TestLoadLastMissingReturnsEmpty(t *testing.T) {
	isolate(t)
	last, err := LoadLast()
	if err != nil {
		t.Fatalf("missing record gave error: %v", err)
	}
	if last.BookID != "" {
		t.Fatalf("missing record gave %+v, want empty", last)
	}
}

func TestSaveLoadLastRoundTrip(t *testing.T) {
	isolate(t)
	want := LastBook{BookID: "abc", BookTitle: "Dune", Author: "Frank Herbert", ChapterTitle: "Chapter 7", Percent: 31}
	if err := SaveLast(want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := LoadLast()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.BookID != want.BookID || got.BookTitle != want.BookTitle || got.Author != want.Author || got.ChapterTitle != want.ChapterTitle || got.Percent != want.Percent {
		t.Fatalf("loaded %+v, want %+v", got, want)
	}
	if got.UpdatedAt.IsZero() || time.Since(got.UpdatedAt) > time.Minute {
		t.Fatalf("UpdatedAt = %v, want a recent timestamp", got.UpdatedAt)
	}
	info, err := os.Stat(Path())
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestLoadLastRejectsCorruptFile(t *testing.T) {
	isolate(t)
	if err := os.MkdirAll(os.Getenv("HOME")+"/.local/share/colophon", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLast(); err == nil {
		t.Fatal("corrupt record gave no error")
	}
}
