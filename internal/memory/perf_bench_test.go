package memory

import (
	"fmt"
	"os"
	"testing"
	"time"
)

var (
	benchStoreSink  *Store
	benchExportSink []byte
)

func perfSetDataDir(b *testing.B) {
	b.Helper()
	old, had := os.LookupEnv("XDG_DATA_HOME")
	if err := os.Setenv("XDG_DATA_HOME", b.TempDir()); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if had {
			_ = os.Setenv("XDG_DATA_HOME", old)
		} else {
			_ = os.Unsetenv("XDG_DATA_HOME")
		}
	})
}

func perfMemoryStore() *Store {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	s := emptyStore()
	for i := 0; i < 200; i++ {
		s.Bookmarks = append(s.Bookmarks, Bookmark{
			ID:        fmt.Sprintf("b%03d", i),
			Name:      fmt.Sprintf("Bookmark %d", i),
			Chapter:   i % 12,
			Line:      i * 3,
			Offset:    i,
			Preview:   fmt.Sprintf("A short preview of the page saved at bookmark %d.", i),
			Percent:   i % 100,
			CreatedAt: now.Add(time.Duration(i) * time.Minute),
		})
		s.Highlights = append(s.Highlights, Highlight{
			ID:          fmt.Sprintf("h%03d", i),
			Chapter:     i % 12,
			StartLine:   i * 2,
			StartOffset: 0,
			EndLine:     i*2 + 1,
			EndOffset:   120,
			Text:        fmt.Sprintf("A highlighted sentence with enough text to resemble a real selection %d.", i),
			Color:       "yellow",
			Note:        fmt.Sprintf("A short note about this highlight %d.", i),
			CreatedAt:   now,
			UpdatedAt:   now,
		})
	}
	for i := 0; i < maxHistory; i++ {
		s.History = append(s.History, HistoryEntry{Chapter: i % 12, Line: i * 4, Offset: 100 + i, At: now.Add(time.Duration(i) * time.Minute)})
	}
	s.Stats = Stats{Seconds: 3600, Sessions: 12, LastRead: now}
	return s
}

func BenchmarkMemoryLoad(b *testing.B) {
	perfSetDataDir(b)
	s := perfMemoryStore()
	if err := s.Save("bench-book"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		loaded, err := Load("bench-book")
		if err != nil {
			b.Fatal(err)
		}
		if len(loaded.Bookmarks) != len(s.Bookmarks) {
			b.Fatal("bookmark count changed")
		}
		benchStoreSink = loaded
	}
}

func BenchmarkMemorySave(b *testing.B) {
	perfSetDataDir(b)
	s := perfMemoryStore()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := s.Save("bench-book"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMemoryExportJSON(b *testing.B) {
	s := perfMemoryStore()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		data, err := s.ExportJSON("Benchmark Book", "Benchmark Author")
		if err != nil {
			b.Fatal(err)
		}
		benchExportSink = data
	}
}
