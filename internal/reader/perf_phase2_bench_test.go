package reader

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func BenchmarkPhase2LargeTXT(b *testing.B) {
	data := perfTextData(45000, 32)
	if len(data) < 10<<20 {
		b.Fatalf("TXT fixture is %d bytes, want >= 10 MB", len(data))
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		content, err := LoadBytes(data, "large.txt")
		if err != nil {
			b.Fatal(err)
		}
		benchContentSink = content
	}
}

func BenchmarkPhase2LargeMarkdown(b *testing.B) {
	data := perfMarkdownData(1900, 32)
	if len(data) < 10<<20 {
		b.Fatalf("Markdown fixture is %d bytes, want >= 10 MB", len(data))
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		content, err := LoadBytes(data, "large.md")
		if err != nil {
			b.Fatal(err)
		}
		benchContentSink = content
	}
}

func perfPhase2EPUBData(chapters, paragraphs int) []byte {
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
	for c := 0; c < chapters; c++ {
		id := fmt.Sprintf("ch%d", c)
		fmt.Fprintf(&manifest, `<item id="%s" href="%s.xhtml" media-type="application/xhtml+xml"/>`, id, id)
		fmt.Fprintf(&spine, `<itemref idref="%s"/>`, id)
		var ch strings.Builder
		fmt.Fprintf(&ch, `<html><head><title>Chapter %d</title></head><body><h1>Chapter %d</h1>`, c+1, c+1)
		for p := 0; p < paragraphs; p++ {
			ch.WriteString("<p>")
			for w := 0; w < 60; w++ {
				state := uint64(c*1000003+p*10007+w*97+1) ^ 0x9e3779b97f4a7c15
				state ^= state << 13
				state ^= state >> 7
				state ^= state << 17
				fmt.Fprintf(&ch, "%08x ", uint32(state))
			}
			ch.WriteString("</p>")
		}
		ch.WriteString("</body></html>")
		add("OEBPS/"+id+".xhtml", ch.String())
	}
	add("OEBPS/content.opf", `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Large Benchmark Book</dc:title><dc:creator>Benchmark Author</dc:creator></metadata><manifest>`+manifest.String()+`</manifest><spine>`+spine.String()+`</spine></package>`)
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func BenchmarkPhase2LargeEPUB(b *testing.B) {
	data := perfPhase2EPUBData(300, 120)
	if len(data) < 10<<20 {
		b.Fatalf("EPUB fixture is %d bytes, want >= 10 MB", len(data))
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		content, err := LoadBytes(data, "large.epub")
		if err != nil {
			b.Fatal(err)
		}
		if len(content.Chapters) != 300 {
			b.Fatalf("chapters = %d, want 300", len(content.Chapters))
		}
		benchContentSink = content
	}
}
