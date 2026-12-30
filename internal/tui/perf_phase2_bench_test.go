package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/aliefe04/colophon/internal/library"
	"github.com/aliefe04/colophon/internal/reader"
)

func perfPhase2LargeBook() *reader.BookContent {
	content := &reader.BookContent{Title: "Large Book", Author: "Benchmark Author", Format: "txt"}
	words := []string{"the", "reader", "colophon", "memory", "highlight", "bookmark", "terminal", "chapter", "page", "column", "text", "library", "search", "sync", "photo", "paragraph", "reading", "night"}
	line := strings.TrimSpace(strings.Repeat(strings.Join(words, " ")+" ", 4)) + "."
	for c := 0; c < 150; c++ {
		ch := reader.Chapter{Title: fmt.Sprintf("Chapter %d", c+1)}
		ch.Lines = make([]string, 400)
		ch.Kinds = make([]reader.LineKind, len(ch.Lines))
		for i := range ch.Lines {
			ch.Lines[i] = line
		}
		content.Chapters = append(content.Chapters, ch)
	}
	return content
}

func perfPhase2LargeReader() readerModel {
	m := newReaderModel(perfPhase2LargeBook(), "large-hash", "Large Book", nil, 120, 40)
	m.ensureLayout()
	return m
}

func BenchmarkPhase2ReaderScrollFrame(b *testing.B) {
	m := perfPhase2LargeReader()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		m.scrollDown(1)
		benchRenderSink = m.render()
	}
	if benchRenderSink == "" {
		b.Fatal("empty render")
	}
}

func perfPhase2ShelfEntries(n int) []library.Entry {
	entries := make([]library.Entry, n)
	for i := range entries {
		entries[i] = library.Entry{
			ID:     fmt.Sprintf("id-%04d", i),
			Path:   fmt.Sprintf("/books/book-%04d.epub", i),
			Title:  fmt.Sprintf("Book Title %04d", i),
			Author: fmt.Sprintf("Author %04d", i),
			Format: "epub",
		}
	}
	return entries
}

func BenchmarkPhase2ShelfSearch500(b *testing.B) {
	entries := perfPhase2ShelfEntries(500)
	m := shelfModel{
		entries:   entries,
		filtered:  entries,
		percents:  make(map[string]int),
		covers:    make(map[string]coverCacheEntry),
		sortOrder: "title",
		width:     120,
		height:    40,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		m.filter = "book"
		m.filtered = filterEntries(entries, m.filter)
		benchRenderSink = m.render()
	}
	if benchRenderSink == "" {
		b.Fatal("empty render")
	}
}
