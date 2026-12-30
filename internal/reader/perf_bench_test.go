package reader

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

var (
	benchContentSink *BookContent
	benchMatchesSink []Match
)

func perfWords(n, seed int) string {
	vocab := []string{
		"the", "reader", "colophon", "memory", "highlight", "bookmark",
		"terminal", "chapter", "page", "column", "text", "library",
		"search", "sync", "photo", "paragraph", "reading", "night",
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(vocab[(seed+i)%len(vocab)])
	}
	return b.String()
}

func perfParagraphs(paragraphs, wordsPerParagraph int) []string {
	out := make([]string, paragraphs)
	for i := range out {
		out[i] = perfWords(wordsPerParagraph, i) + "."
	}
	return out
}

func perfTextData(paragraphs, wordsPerParagraph int) []byte {
	paras := perfParagraphs(paragraphs, wordsPerParagraph)
	return []byte(strings.Join(paras, "\n\n") + "\n")
}

func perfEPUBData(chapters, paragraphs, wordsPerParagraph int) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			panic(err)
		}
	}
	mw, err := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	if err != nil {
		panic(err)
	}
	if _, err := mw.Write([]byte("application/epub+zip")); err != nil {
		panic(err)
	}
	add("META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`)
	var manifest, spine strings.Builder
	for i := 0; i < chapters; i++ {
		id := fmt.Sprintf("ch%d", i)
		fmt.Fprintf(&manifest, `<item id="%s" href="%s.xhtml" media-type="application/xhtml+xml"/>`, id, id)
		fmt.Fprintf(&spine, `<itemref idref="%s"/>`, id)
		var ch strings.Builder
		fmt.Fprintf(&ch, `<html><head><title>Chapter %d</title></head><body><h1>Chapter %d</h1>`, i+1, i+1)
		for _, p := range perfParagraphs(paragraphs, wordsPerParagraph) {
			ch.WriteString("<p>")
			ch.WriteString(p)
			ch.WriteString("</p>")
		}
		ch.WriteString("</body></html>")
		add("OEBPS/"+id+".xhtml", ch.String())
	}
	add("OEBPS/content.opf", `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Benchmark Book</dc:title><dc:creator>Benchmark Author</dc:creator></metadata><manifest>`+manifest.String()+`</manifest><spine>`+spine.String()+`</spine></package>`)
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func perfMarkdownData(chapters, paragraphs int) []byte {
	var b strings.Builder
	for c := 0; c < chapters; c++ {
		fmt.Fprintf(&b, "## Chapter %d\n\n", c+1)
		for _, p := range perfParagraphs(paragraphs, 24) {
			b.WriteString("*")
			b.WriteString(p)
			b.WriteString("*\n\n")
		}
	}
	return []byte(b.String())
}

func perfHTMLData(sections, paragraphs int) []byte {
	var b strings.Builder
	b.WriteString("<html><head><title>Benchmark HTML</title></head><body>")
	for s := 0; s < sections; s++ {
		fmt.Fprintf(&b, "<h2>Section %d</h2>", s+1)
		for _, p := range perfParagraphs(paragraphs, 24) {
			b.WriteString("<p>")
			b.WriteString(p)
			b.WriteString("</p>")
		}
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}

func BenchmarkLoadTXT(b *testing.B) {
	data := perfTextData(800, 32)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		content, err := LoadBytes(data, "bench.txt")
		if err != nil {
			b.Fatal(err)
		}
		benchContentSink = content
	}
}

func BenchmarkLoadMarkdown(b *testing.B) {
	data := perfMarkdownData(16, 32)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		content, err := LoadBytes(data, "bench.md")
		if err != nil {
			b.Fatal(err)
		}
		benchContentSink = content
	}
}

func BenchmarkLoadHTML(b *testing.B) {
	data := perfHTMLData(16, 32)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		content, err := LoadBytes(data, "bench.html")
		if err != nil {
			b.Fatal(err)
		}
		benchContentSink = content
	}
}

func BenchmarkLoadEPUB(b *testing.B) {
	data := perfEPUBData(24, 40, 24)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		content, err := LoadBytes(data, "bench.epub")
		if err != nil {
			b.Fatal(err)
		}
		if len(content.Chapters) != 24 {
			b.Fatalf("chapters = %d, want 24", len(content.Chapters))
		}
		benchContentSink = content
	}
}

func perfSearchContent(b *testing.B) *BookContent {
	content, err := LoadBytes(perfEPUBData(24, 40, 24), "bench.epub")
	if err != nil {
		b.Fatal(err)
	}
	return content
}

func BenchmarkFindMatchesCommon(b *testing.B) {
	content := perfSearchContent(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		matches := FindMatches(content, "the")
		if len(matches) == 0 {
			b.Fatal("no matches")
		}
		benchMatchesSink = matches
	}
}

func BenchmarkFindMatchesRare(b *testing.B) {
	content := perfSearchContent(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		matches := FindMatches(content, "colophon")
		if len(matches) == 0 {
			b.Fatal("no matches")
		}
		benchMatchesSink = matches
	}
}

func BenchmarkWrapLine(b *testing.B) {
	line := perfWords(60, 0) + "."
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		rows := WrapLine(line, 72)
		if len(rows) == 0 {
			b.Fatal("no rows")
		}
	}
}
