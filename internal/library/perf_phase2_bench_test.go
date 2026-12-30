package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func perfPhase2LibraryFixture(b *testing.B) (root string, total int) {
	b.Helper()
	root = b.TempDir()
	txt := strings.Repeat("A benchmark paragraph with enough words to make a realistic text file.\n\n", 80)
	for i := 0; i < 500; i++ {
		path := filepath.Join(root, fmt.Sprintf("txt-book-%03d.txt", i))
		if err := os.WriteFile(path, []byte(txt), 0o644); err != nil {
			b.Fatal(err)
		}
		total++
	}
	for i := 0; i < 500; i++ {
		epub := perfLibraryEPUB(fmt.Sprintf("EPUB Book %03d", i), 2, 10)
		path := filepath.Join(root, fmt.Sprintf("epub-book-%03d.epub", i))
		if err := os.WriteFile(path, epub, 0o644); err != nil {
			b.Fatal(err)
		}
		total++
	}
	return root, total
}

func BenchmarkPhase2Scan1000Cold(b *testing.B) {
	dataRoot := perfSetDataDir(b)
	root, want := perfPhase2LibraryFixture(b)
	indexPath := filepath.Join(dataRoot, "library", "index.json")
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = os.Remove(indexPath)
		entries, err := Scan([]string{root})
		if err != nil {
			b.Fatal(err)
		}
		if len(entries) != want {
			b.Fatalf("entries = %d, want %d", len(entries), want)
		}
		benchEntriesSink = entries
	}
}

func BenchmarkPhase2Scan1000Warm(b *testing.B) {
	perfSetDataDir(b)
	root, want := perfPhase2LibraryFixture(b)
	entries, err := Scan([]string{root})
	if err != nil {
		b.Fatal(err)
	}
	if len(entries) != want {
		b.Fatalf("entries = %d, want %d", len(entries), want)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		entries, err := Scan([]string{root})
		if err != nil {
			b.Fatal(err)
		}
		if len(entries) != want {
			b.Fatalf("entries = %d, want %d", len(entries), want)
		}
		benchEntriesSink = entries
	}
}
