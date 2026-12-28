package reader

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func formatTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: uint8(20 + x), G: uint8(30 + y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

type formatZipEntry struct {
	name string
	data []byte
}

func formatTestZip(t *testing.T, entries []formatZipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", e.name, err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatalf("write zip entry %s: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

const formatTestEPUBChapter = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Chapter Title</title></head>
<body>
<h1>Chapter Heading</h1>
<p>Hello EPUB.</p>
</body>
</html>`

func formatTestEPUB(t *testing.T, opf string, files map[string][]byte) []byte {
	t.Helper()
	entries := []formatZipEntry{
		{name: "mimetype", data: []byte("application/epub+zip")},
		{name: "META-INF/container.xml", data: []byte(`<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)},
		{name: "OEBPS/content.opf", data: []byte(opf)},
		{name: "OEBPS/ch1.xhtml", data: []byte(formatTestEPUBChapter)},
	}
	for name, data := range files {
		entries = append(entries, formatZipEntry{name: name, data: data})
	}
	return formatTestZip(t, entries)
}

func formatLoadBothWays(t *testing.T, data []byte, name string) (*BookContent, *BookContent) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write temp book: %v", err)
	}
	fileBook, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile(%s): %v", name, err)
	}
	bytesBook, err := LoadBytes(data, name)
	if err != nil {
		t.Fatalf("LoadBytes(%s): %v", name, err)
	}
	return fileBook, bytesBook
}

func formatFindLine(ch Chapter, line string) int {
	for i, l := range ch.Lines {
		if l == line {
			return i
		}
	}
	return -1
}

func formatRequireLine(t *testing.T, ch Chapter, line string, kind LineKind) int {
	t.Helper()
	idx := formatFindLine(ch, line)
	if idx < 0 {
		t.Fatalf("line %q not found in chapter %q; lines: %q", line, ch.Title, ch.Lines)
	}
	if got := ch.KindAt(idx); got != kind {
		t.Fatalf("line %q kind = %v, want %v", line, got, kind)
	}
	return idx
}

func formatRequireSpan(t *testing.T, ch Chapter, line, sub string, italic, bold, under bool) {
	t.Helper()
	idx := formatFindLine(ch, line)
	if idx < 0 {
		t.Fatalf("line %q not found; lines: %q", line, ch.Lines)
	}
	start := strings.Index(line, sub)
	if start < 0 {
		t.Fatalf("substring %q not in line %q", sub, line)
	}
	end := start + len(sub)
	for _, sp := range ch.SpansAt(idx) {
		if sp.Start == start && sp.End == end && sp.Italic == italic && sp.Bold == bold && sp.Under == under {
			return
		}
	}
	t.Fatalf("line %q missing span %q (%d-%d) italic=%v bold=%v under=%v; spans: %+v",
		line, sub, start, end, italic, bold, under, ch.SpansAt(idx))
}

func TestLoadEPUBMetadata(t *testing.T) {
	pngData := formatTestPNG(t, 2, 2)
	opfWithProperty := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>Format Book</dc:title>
    <dc:creator>Jane Doe</dc:creator>
    <dc:creator>John Roe</dc:creator>
  </metadata>
  <manifest>
    <item id="cover" href="cover.png" media-type="image/png" properties="cover-image"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`

	t.Run("cover-image property", func(t *testing.T) {
		data := formatTestEPUB(t, opfWithProperty, map[string][]byte{"OEBPS/cover.png": pngData})
		fileBook, bytesBook := formatLoadBothWays(t, data, "story.epub")
		check := func(c *BookContent) {
			t.Helper()
			if c.Format != "epub" {
				t.Fatalf("Format = %q, want epub", c.Format)
			}
			if c.Title != "Format Book" {
				t.Fatalf("Title = %q, want Format Book", c.Title)
			}
			if c.Author != "Jane Doe, John Roe" {
				t.Fatalf("Author = %q, want Jane Doe, John Roe", c.Author)
			}
			if c.Cover == nil {
				t.Fatal("Cover = nil, want embedded cover")
			}
			if c.Cover.Width != 2 || c.Cover.Height != 2 || len(c.Cover.Data) == 0 {
				t.Fatalf("Cover = %dx%d with %d bytes", c.Cover.Width, c.Cover.Height, len(c.Cover.Data))
			}
			if !strings.HasSuffix(c.Cover.Name, "cover.png") {
				t.Fatalf("Cover.Name = %q, want cover.png suffix", c.Cover.Name)
			}
			if len(c.Chapters) == 0 {
				t.Fatal("no chapters")
			}
			ch := c.Chapters[0]
			if ch.Title != "Chapter Title" {
				t.Fatalf("chapter title = %q, want Chapter Title", ch.Title)
			}
			if formatFindLine(ch, "Hello EPUB.") < 0 {
				t.Fatalf("chapter lines missing body text: %q", ch.Lines)
			}
		}
		check(fileBook)
		check(bytesBook)

		direct, err := ParseEPUB(data)
		if err != nil {
			t.Fatalf("ParseEPUB: %v", err)
		}
		check(direct)
	})

	t.Run("meta cover and filename title fallback", func(t *testing.T) {
		opf := `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata>
    <meta name="cover" content="coveritem"/>
  </metadata>
  <manifest>
    <item id="coveritem" href="cover.png" media-type="image/png"/>
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="ch1"/></spine>
</package>`
		data := formatTestEPUB(t, opf, map[string][]byte{"OEBPS/cover.png": pngData})
		fileBook, bytesBook := formatLoadBothWays(t, data, "fallback.epub")
		for _, c := range []*BookContent{fileBook, bytesBook} {
			if c.Format != "epub" || c.Title != "fallback" {
				t.Fatalf("Format=%q Title=%q, want epub/fallback", c.Format, c.Title)
			}
			if c.Author != "" {
				t.Fatalf("Author = %q, want empty", c.Author)
			}
			if c.Cover == nil || c.Cover.Width != 2 || c.Cover.Height != 2 {
				t.Fatalf("Cover = %+v, want 2x2 cover", c.Cover)
			}
		}
	})
}

func TestLoadMarkdown(t *testing.T) {
	data := "Before the first\nheading.\n\n" +
		"# First Chapter\n\n" +
		"Intro with *italic* and **bold** and [link](https://example.com).\n\n" +
		"> Quoted line.\n\n" +
		"- item one\n- item two\n\n" +
		"1. first\n2. second\n\n" +
		"### Sub heading\n\n" +
		"```\ncode line  \nsecond line\n```\n\n" +
		"---\n"

	fileBook, bytesBook := formatLoadBothWays(t, []byte(data), "notes.md")
	for _, c := range []*BookContent{fileBook, bytesBook} {
		if c.Format != "markdown" {
			t.Fatalf("Format = %q, want markdown", c.Format)
		}
		if c.Title != "notes" {
			t.Fatalf("Title = %q, want notes fallback", c.Title)
		}
		if len(c.Chapters) != 2 {
			t.Fatalf("chapters = %d, want 2: %+v", len(c.Chapters), c.Chapters)
		}
		first := c.Chapters[0]
		if first.Title != "" {
			t.Fatalf("first chapter title = %q, want empty", first.Title)
		}
		if len(first.Lines) != 1 || first.Lines[0] != "Before the first heading." {
			t.Fatalf("first chapter lines = %q", first.Lines)
		}

		ch := c.Chapters[1]
		if ch.Title != "First Chapter" {
			t.Fatalf("second chapter title = %q, want First Chapter", ch.Title)
		}
		if formatFindLine(ch, "First Chapter") >= 0 {
			t.Fatalf("duplicate heading line found in %q", ch.Lines)
		}
		formatRequireLine(t, ch, "Intro with italic and bold and link.", LineBody)
		formatRequireSpan(t, ch, "Intro with italic and bold and link.", "italic", true, false, false)
		formatRequireSpan(t, ch, "Intro with italic and bold and link.", "bold", false, true, false)
		formatRequireSpan(t, ch, "Intro with italic and bold and link.", "link", false, false, true)
		formatRequireLine(t, ch, "Quoted line.", LineQuote)
		formatRequireLine(t, ch, "• item one", LineBody)
		formatRequireLine(t, ch, "• item two", LineBody)
		formatRequireLine(t, ch, "1. first", LineBody)
		formatRequireLine(t, ch, "2. second", LineBody)
		formatRequireLine(t, ch, "Sub heading", LineHeading)
		formatRequireLine(t, ch, "code line", LineBody)
		formatRequireLine(t, ch, "second line", LineBody)
		if formatFindLine(ch, "code line  ") >= 0 {
			t.Fatal("code block line kept trailing spaces")
		}
		if formatFindLine(ch, "---") >= 0 {
			t.Fatal("thematic break was not skipped")
		}
	}
}

func TestLoadHTMLExtraction(t *testing.T) {
	t.Run("title element and duplicate first heading", func(t *testing.T) {
		data := `<!DOCTYPE html><html><head><title>My Page</title></head><body>
<h1>My Page</h1>
<p>Hello <em>italic</em> and <strong>bold</strong> <a href="/x">link</a>.</p>
<blockquote><p>Quoted paragraph.</p></blockquote>
</body></html>`
		fileBook, bytesBook := formatLoadBothWays(t, []byte(data), "page.html")
		for _, c := range []*BookContent{fileBook, bytesBook} {
			if c.Format != "html" {
				t.Fatalf("Format = %q, want html", c.Format)
			}
			if c.Title != "My Page" {
				t.Fatalf("Title = %q, want My Page", c.Title)
			}
			if len(c.Chapters) == 0 {
				t.Fatal("no chapters")
			}
			ch := c.Chapters[0]
			if ch.Title != "" {
				t.Fatalf("chapter title = %q, want empty to keep h1 line", ch.Title)
			}
			formatRequireLine(t, ch, "My Page", LineHeading)
			formatRequireLine(t, ch, "Hello italic and bold link.", LineBody)
			formatRequireSpan(t, ch, "Hello italic and bold link.", "italic", true, false, false)
			formatRequireSpan(t, ch, "Hello italic and bold link.", "bold", false, true, false)
			formatRequireSpan(t, ch, "Hello italic and bold link.", "link", false, false, true)
			formatRequireLine(t, ch, "Quoted paragraph.", LineQuote)
		}
	})

	t.Run("title element without matching heading", func(t *testing.T) {
		data := `<html><head><title>Guide</title></head><body><p>Body text.</p></body></html>`
		c, err := LoadBytes([]byte(data), "guide.htm")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Format != "html" || c.Title != "Guide" {
			t.Fatalf("Format=%q Title=%q, want html/Guide", c.Format, c.Title)
		}
		if len(c.Chapters) != 1 || c.Chapters[0].Title != "Guide" {
			t.Fatalf("chapters = %+v, want one chapter titled Guide", c.Chapters)
		}
		if formatFindLine(c.Chapters[0], "Body text.") < 0 {
			t.Fatalf("body line missing: %q", c.Chapters[0].Lines)
		}
	})

	t.Run("first heading fallback title", func(t *testing.T) {
		data := `<html><body><h1>Heading Text</h1><p>More.</p></body></html>`
		c, err := LoadBytes([]byte(data), "heading.xhtml")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Format != "html" || c.Title != "Heading Text" {
			t.Fatalf("Format=%q Title=%q, want html/Heading Text", c.Format, c.Title)
		}
		if len(c.Chapters) != 1 || c.Chapters[0].Title != "" {
			t.Fatalf("chapter = %+v, want empty title with kept h1 line", c.Chapters)
		}
		formatRequireLine(t, c.Chapters[0], "Heading Text", LineHeading)
	})

	t.Run("filename title fallback when empty", func(t *testing.T) {
		data := `<html><body><p>Only text.</p></body></html>`
		c, err := LoadBytes([]byte(data), "bare.html")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Title != "bare" {
			t.Fatalf("Title = %q, want bare fallback", c.Title)
		}
		if len(c.Chapters) != 1 || c.Chapters[0].Title != "" {
			t.Fatalf("chapter = %+v, want empty title", c.Chapters)
		}
	})
}

func TestLoadFB2(t *testing.T) {
	coverPNG := formatTestPNG(t, 2, 3)
	coverB64 := base64.StdEncoding.EncodeToString(coverPNG)
	if len(coverB64) > 8 {
		coverB64 = coverB64[:8] + "\n" + coverB64[8:]
	}
	fb2 := `<?xml version="1.0" encoding="UTF-8"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">
<description>
  <title-info>
    <author><first-name>Jane</first-name><last-name>Doe</last-name></author>
    <author><first-name>John</first-name><middle-name>Q</middle-name><last-name>Public</last-name></author>
    <book-title>FB2 Book</book-title>
    <coverpage><image l:href="#cover.png"/></coverpage>
  </title-info>
</description>
<body>
  <title><p>FB2 Book</p></title>
  <section>
    <title><p>Chapter One</p></title>
    <p>Plain <emphasis>italic</emphasis> and <strong>bold</strong> text.</p>
    <subtitle>Sub title</subtitle>
    <cite><p>Quoted text.</p></cite>
    <epigraph><p>Epigraph text.</p></epigraph>
    <empty-line/>
    <p>Second <emphasis type="italic">it</emphasis>.</p>
  </section>
  <section>
    <title><p>Chapter Two</p></title>
    <p>More text.</p>
  </section>
</body>
<binary id="cover.png" content-type="image/png">` + coverB64 + `</binary>
</FictionBook>`

	fileBook, bytesBook := formatLoadBothWays(t, []byte(fb2), "story.fb2")
	for _, c := range []*BookContent{fileBook, bytesBook} {
		if c.Format != "fb2" {
			t.Fatalf("Format = %q, want fb2", c.Format)
		}
		if c.Title != "FB2 Book" {
			t.Fatalf("Title = %q, want FB2 Book", c.Title)
		}
		if c.Author != "Jane Doe, John Q Public" {
			t.Fatalf("Author = %q", c.Author)
		}
		if c.Cover == nil || c.Cover.Width != 2 || c.Cover.Height != 3 {
			t.Fatalf("Cover = %+v, want 2x3 cover", c.Cover)
		}
		if len(c.Chapters) != 2 {
			t.Fatalf("chapters = %d, want 2: %+v", len(c.Chapters), c.Chapters)
		}
		if c.Chapters[0].Title != "Chapter One" || c.Chapters[1].Title != "Chapter Two" {
			t.Fatalf("chapter titles = %q, %q", c.Chapters[0].Title, c.Chapters[1].Title)
		}
		ch := c.Chapters[0]
		formatRequireLine(t, ch, "Plain italic and bold text.", LineBody)
		formatRequireSpan(t, ch, "Plain italic and bold text.", "italic", true, false, false)
		formatRequireSpan(t, ch, "Plain italic and bold text.", "bold", false, true, false)
		formatRequireLine(t, ch, "Sub title", LineHeading)
		formatRequireLine(t, ch, "Quoted text.", LineQuote)
		formatRequireLine(t, ch, "Epigraph text.", LineEpigraph)
		formatRequireLine(t, ch, "Second it.", LineBody)
		formatRequireSpan(t, ch, "Second it.", "it", true, false, false)
		for _, line := range ch.Lines {
			if line == "" {
				t.Fatal("empty-line element produced a blank line")
			}
		}
		if formatFindLine(ch, "FB2 Book") >= 0 {
			t.Fatalf("body-level title leaked into chapter lines: %q", ch.Lines)
		}
	}

	t.Run("filename title fallback", func(t *testing.T) {
		data := `<FictionBook><body><section><p>Just text.</p></section></body></FictionBook>`
		c, err := LoadBytes([]byte(data), "untitled.fb2")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Title != "untitled" || c.Format != "fb2" {
			t.Fatalf("Title=%q Format=%q, want untitled/fb2", c.Title, c.Format)
		}
		if len(c.Chapters) != 1 || c.Chapters[0].Title != "" {
			t.Fatalf("chapters = %+v", c.Chapters)
		}
	})
}

func TestLoadCBZ(t *testing.T) {
	png1 := formatTestPNG(t, 2, 2)
	png2 := formatTestPNG(t, 3, 3)
	png10 := formatTestPNG(t, 4, 4)
	archive := formatTestZip(t, []formatZipEntry{
		{name: "page10.png", data: png10},
		{name: "page2.png", data: png2},
		{name: "notes.txt", data: []byte("not an image")},
		{name: "broken.jpg", data: []byte("not really jpeg")},
		{name: "page1.png", data: png1},
	})

	fileBook, bytesBook := formatLoadBothWays(t, archive, "comic.cbz")
	for _, c := range []*BookContent{fileBook, bytesBook} {
		if c.Format != "cbz" {
			t.Fatalf("Format = %q, want cbz", c.Format)
		}
		if c.Title != "comic" {
			t.Fatalf("Title = %q, want comic fallback", c.Title)
		}
		if len(c.Chapters) != 3 {
			t.Fatalf("pages = %d, want 3: %+v", len(c.Chapters), c.Chapters)
		}
		wantNames := []string{"page1.png", "page2.png", "page10.png"}
		wantWidths := []int{2, 3, 4}
		for i, ch := range c.Chapters {
			if ch.Title != "" || ch.TitleHeight() != 0 {
				t.Fatalf("page %d title = %q height = %d, want empty/0", i, ch.Title, ch.TitleHeight())
			}
			if len(ch.Lines) != 1 || ch.Lines[0] != "" || ch.KindAt(0) != LineBody {
				t.Fatalf("page %d lines/kinds = %q/%v", i, ch.Lines, ch.Kinds)
			}
			if len(ch.Images) != 1 {
				t.Fatalf("page %d images = %d, want 1", i, len(ch.Images))
			}
			img := ch.Images[0]
			if img.Name != wantNames[i] {
				t.Fatalf("page %d image name = %q, want %q", i, img.Name, wantNames[i])
			}
			if img.Width != wantWidths[i] || img.Height != wantWidths[i] {
				t.Fatalf("page %d image = %dx%d, want %dx%d", i, img.Width, img.Height, wantWidths[i], wantWidths[i])
			}
			if len(img.Data) == 0 || img.LineOffset != 0 {
				t.Fatalf("page %d image data/offset = %d/%d", i, len(img.Data), img.LineOffset)
			}
		}
		if c.Cover == nil || c.Cover.Name != "page1.png" || c.Cover.Width != 2 {
			t.Fatalf("Cover = %+v, want first page image", c.Cover)
		}
	}

	t.Run("no usable images", func(t *testing.T) {
		empty := formatTestZip(t, []formatZipEntry{
			{name: "readme.txt", data: []byte("hello")},
			{name: "broken.png", data: []byte("damaged")},
		})
		if _, err := LoadBytes(empty, "empty.cbz"); err == nil {
			t.Fatal("LoadBytes succeeded for CBZ with no usable images")
		}
	})
}

func TestLoadTXT(t *testing.T) {
	data := []byte("Hello world\n\nSecond line \n")
	fileBook, bytesBook := formatLoadBothWays(t, data, "notes.txt")
	for _, c := range []*BookContent{fileBook, bytesBook} {
		if c.Format != "txt" {
			t.Fatalf("Format = %q, want txt", c.Format)
		}
		if c.Title != "notes" {
			t.Fatalf("Title = %q, want notes fallback", c.Title)
		}
		if len(c.Chapters) != 1 || len(c.Chapters[0].Lines) != 2 {
			t.Fatalf("chapters = %+v", c.Chapters)
		}
		if c.Chapters[0].Lines[0] != "Hello world" || c.Chapters[0].Lines[1] != "Second line" {
			t.Fatalf("lines = %q", c.Chapters[0].Lines)
		}
	}

	emptyName, err := LoadBytes(data, "")
	if err != nil {
		t.Fatalf("LoadBytes empty name: %v", err)
	}
	if emptyName.Format != "txt" || emptyName.Title != "" {
		t.Fatalf("Format=%q Title=%q, want txt/empty", emptyName.Format, emptyName.Title)
	}
}

func TestFormatSniffingAndSupport(t *testing.T) {
	want := []string{".epub", ".txt", ".md", ".markdown", ".html", ".htm", ".xhtml", ".fb2", ".cbz", ".pdf"}
	if got := SupportedExtensions(); !slices.Equal(got, want) {
		t.Fatalf("SupportedExtensions() = %v, want %v", got, want)
	}
	if !IsSupported("Book.EPUB") {
		t.Fatal("IsSupported(Book.EPUB) = false")
	}
	if IsSupported("book.docx") {
		t.Fatal("IsSupported(book.docx) = true")
	}

	t.Run("epub sniff", func(t *testing.T) {
		epub := createTestEPUB(t)
		c, err := LoadBytes(epub, "")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Format != "epub" || c.Title != "Test Book" {
			t.Fatalf("Format=%q Title=%q, want epub/Test Book", c.Format, c.Title)
		}
	})

	t.Run("html sniff", func(t *testing.T) {
		data := `<html><head><title>Sniff HTML</title></head><body><p>Body.</p></body></html>`
		c, err := LoadBytes([]byte(data), "upload.unknown")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Format != "html" || c.Title != "Sniff HTML" {
			t.Fatalf("Format=%q Title=%q, want html/Sniff HTML", c.Format, c.Title)
		}
	})

	t.Run("fb2 sniff", func(t *testing.T) {
		data := `<FictionBook><description><title-info><book-title>Sniff FB2</book-title></title-info></description><body><section><title><p>One</p></title><p>Text.</p></section></body></FictionBook>`
		c, err := LoadBytes([]byte(data), "")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Format != "fb2" || c.Title != "Sniff FB2" {
			t.Fatalf("Format=%q Title=%q, want fb2/Sniff FB2", c.Format, c.Title)
		}
	})

	t.Run("plain text sniff", func(t *testing.T) {
		c, err := LoadBytes([]byte("Just plain text.\n"), "plain.unknown")
		if err != nil {
			t.Fatalf("LoadBytes: %v", err)
		}
		if c.Format != "txt" || c.Title != "plain" {
			t.Fatalf("Format=%q Title=%q, want txt/plain", c.Format, c.Title)
		}
	})

	t.Run("unknown binary error", func(t *testing.T) {
		data := []byte{0, 1, 2, 3, 4, 5}
		if _, err := LoadBytes(data, "file.docx"); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Fatalf("LoadBytes binary error = %v, want unsupported error", err)
		}
		path := filepath.Join(t.TempDir(), "file.docx")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadFile(path); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Fatalf("LoadFile binary error = %v, want unsupported error", err)
		}
	})

	t.Run("non epub zip error", func(t *testing.T) {
		archive := formatTestZip(t, []formatZipEntry{{name: "readme.txt", data: []byte("hello")}})
		if _, err := LoadBytes(archive, "unknown.zip"); err == nil {
			t.Fatal("LoadBytes succeeded for non-EPUB zip")
		}
	})
}

func TestLoadPDF(t *testing.T) {
	scriptDir := t.TempDir()
	scriptPath := filepath.Join(scriptDir, "pdftotext")
	script := "#!/bin/sh\n" +
		"printf 'First page line one\\nFirst page line two\\n\\fSecond page line\\n'\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake pdftotext: %v", err)
	}
	t.Setenv("PATH", scriptDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	pdfData := []byte("%PDF-1.4\nfake pdf body\n")
	fileBook, bytesBook := formatLoadBothWays(t, pdfData, "doc.pdf")
	for _, c := range []*BookContent{fileBook, bytesBook} {
		if c.Format != "pdf" {
			t.Fatalf("Format = %q, want pdf", c.Format)
		}
		if c.Title != "doc" {
			t.Fatalf("Title = %q, want doc fallback", c.Title)
		}
		if len(c.Chapters) != 2 {
			t.Fatalf("pages = %d, want 2: %+v", len(c.Chapters), c.Chapters)
		}
		if c.Chapters[0].Title != "" || c.Chapters[1].Title != "" {
			t.Fatalf("page titles = %q, %q, want empty", c.Chapters[0].Title, c.Chapters[1].Title)
		}
		wantFirst := []string{"First page line one", "First page line two"}
		if !slices.Equal(c.Chapters[0].Lines, wantFirst) {
			t.Fatalf("page 1 lines = %q, want %q", c.Chapters[0].Lines, wantFirst)
		}
		if !slices.Equal(c.Chapters[1].Lines, []string{"Second page line"}) {
			t.Fatalf("page 2 lines = %q", c.Chapters[1].Lines)
		}
	}

	sniffed, err := LoadBytes(pdfData, "")
	if err != nil {
		t.Fatalf("LoadBytes sniffed PDF: %v", err)
	}
	if sniffed.Format != "pdf" || sniffed.Title != "" {
		t.Fatalf("Format=%q Title=%q, want pdf/empty", sniffed.Format, sniffed.Title)
	}
	if len(sniffed.Chapters) != 2 {
		t.Fatalf("sniffed PDF pages = %d, want 2", len(sniffed.Chapters))
	}

	if _, err := parsePDFText(" \f \n"); err == nil || err.Error() != "PDF contains no extractable text" {
		t.Fatalf("parsePDFText empty error = %v", err)
	}

	t.Run("missing pdftotext", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, err := LoadBytes(pdfData, "doc.pdf")
		if err == nil || (!strings.Contains(err.Error(), "pdftotext") && !strings.Contains(err.Error(), "poppler-utils")) {
			t.Fatalf("missing pdftotext error = %v", err)
		}
	})
}
