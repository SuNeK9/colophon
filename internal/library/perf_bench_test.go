package library

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var benchEntriesSink []Entry

func perfLibraryEPUB(title string, chapters, paragraphs int) []byte {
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
		for p := 0; p < paragraphs; p++ {
			fmt.Fprintf(&ch, "<p>%s paragraph %d of a benchmark book with enough words to wrap across several terminal rows.</p>", title, p+1)
		}
		ch.WriteString("</body></html>")
		add("OEBPS/"+id+".xhtml", ch.String())
	}
	add("OEBPS/content.opf", `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>`+title+`</dc:title></metadata><manifest>`+manifest.String()+`</manifest><spine>`+spine.String()+`</spine></package>`)
	if err := zw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func perfSetDataDir(b *testing.B) string {
	b.Helper()
	root := b.TempDir()
	old, had := os.LookupEnv("XDG_DATA_HOME")
	if err := os.Setenv("XDG_DATA_HOME", root); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if had {
			_ = os.Setenv("XDG_DATA_HOME", old)
		} else {
			_ = os.Unsetenv("XDG_DATA_HOME")
		}
	})
	return filepath.Join(root, "colophon")
}

func perfLibraryFixture(b *testing.B) (root string, total int) {
	b.Helper()
	root = b.TempDir()
	for i := 0; i < 10; i++ {
		txt := strings.Repeat("A benchmark paragraph with enough words to make a realistic text file.\n\n", 200)
		path := filepath.Join(root, fmt.Sprintf("txt-book-%02d.txt", i))
		if err := os.WriteFile(path, []byte(txt), 0o644); err != nil {
			b.Fatal(err)
		}
		total++
	}
	for i := 0; i < 10; i++ {
		epub := perfLibraryEPUB(fmt.Sprintf("EPUB Book %02d", i), 4, 20)
		path := filepath.Join(root, fmt.Sprintf("epub-book-%02d.epub", i))
		if err := os.WriteFile(path, epub, 0o644); err != nil {
			b.Fatal(err)
		}
		total++
	}
	return root, total
}

func BenchmarkScanCold(b *testing.B) {
	dataRoot := perfSetDataDir(b)
	root, want := perfLibraryFixture(b)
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

func BenchmarkScanWarm(b *testing.B) {
	perfSetDataDir(b)
	root, want := perfLibraryFixture(b)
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
