package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/aliefe04/colophon/internal/reader"
)

var (
	benchRenderSink string
	benchLayoutSink *readerLayout
)

func perfBookContent() *reader.BookContent {
	content := &reader.BookContent{Title: "Benchmark Book", Author: "Benchmark Author", Format: "txt"}
	words := []string{"the", "reader", "colophon", "memory", "highlight", "bookmark", "terminal", "chapter", "page", "column", "text", "library"}
	line := strings.Repeat(strings.Join(words, " ")+" ", 4)
	line = strings.TrimSpace(line) + "."
	for c := 0; c < 12; c++ {
		ch := reader.Chapter{Title: fmt.Sprintf("Chapter %d", c+1)}
		ch.Lines = make([]string, 80)
		ch.Kinds = make([]reader.LineKind, len(ch.Lines))
		for i := range ch.Lines {
			ch.Lines[i] = line
		}
		content.Chapters = append(content.Chapters, ch)
	}
	return content
}

func perfReaderModel() readerModel {
	return newReaderModel(perfBookContent(), "bench-hash", "Benchmark Book", nil, 120, 40)
}

func BenchmarkReaderLayoutBuild(b *testing.B) {
	m := perfReaderModel()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		m.layout = nil
		m.ensureLayout()
		benchLayoutSink = m.layout
	}
	if benchLayoutSink == nil || len(benchLayoutSink.rows) == 0 {
		b.Fatal("empty layout")
	}
}

func BenchmarkReaderRender(b *testing.B) {
	m := perfReaderModel()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		benchRenderSink = m.render()
	}
}

func BenchmarkReaderPageTurnRender(b *testing.B) {
	m := perfReaderModel()
	rows := m.pageSize()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		m.scrollDown(rows)
		benchRenderSink = m.render()
	}
	if benchRenderSink == "" {
		b.Fatal("empty render")
	}
}
