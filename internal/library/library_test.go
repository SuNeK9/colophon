package library

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aliefe04/colophon/internal/config"
)

func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	return home
}

func writeData(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func makePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	img.Set(1, 1, color.RGBA{R: 40, G: 200, B: 40, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// makeEPUB builds a minimal EPUB with the given metadata and optional cover.
func makeEPUB(t *testing.T, title, author string, cover []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeZip := func(name string, data []byte, store bool) {
		t.Helper()
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if store {
			hdr.Method = zip.Store
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}

	writeZip("mimetype", []byte("application/epub+zip"), true)
	writeZip("META-INF/container.xml", []byte(`<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`), false)

	coverItem := ""
	if cover != nil {
		coverItem = `    <item id="cover-image" href="cover.png" media-type="image/png" properties="cover-image"/>` + "\n"
	}
	opf := `<?xml version="1.0" encoding="utf-8"?>
<package version="3.0" unique-identifier="bookid" xmlns="http://www.idpf.org/2007/opf">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="bookid">urn:uuid:test-book</dc:identifier>
    <dc:title>` + title + `</dc:title>
    <dc:creator>` + author + `</dc:creator>
    <dc:language>en</dc:language>
    <meta name="cover" content="cover-image"/>
  </metadata>
  <manifest>
` + coverItem + `    <item id="chapter1" href="chapter1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chapter1"/>
  </spine>
</package>`
	writeZip("OEBPS/content.opf", []byte(opf), false)
	writeZip("OEBPS/chapter1.xhtml", []byte(`<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>`+title+`</title></head>
<body>
<h1>Chapter One</h1>
<p>Hello from the test book.</p>
</body>
</html>`), false)
	if cover != nil {
		writeZip("OEBPS/cover.png", cover, false)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func TestScanFindsSupportedIgnoresHiddenAndUnsupported(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	textData := []byte("A plain text book.\nSecond line.\n")
	mdData := []byte("# Markdown Book\n\nSome text.\n")
	epubData := makeEPUB(t, "Novel", "Writer", nil)

	writeData(t, filepath.Join(books, "a.txt"), textData)
	writeData(t, filepath.Join(books, "nested", "b.md"), mdData)
	writeData(t, filepath.Join(books, "c.epub"), epubData)
	writeData(t, filepath.Join(books, "notes.bin"), []byte("not a book"))
	writeData(t, filepath.Join(books, ".hidden.txt"), []byte("hidden"))
	writeData(t, filepath.Join(books, ".secret", "inside.txt"), []byte("hidden dir"))

	// A trailing ".." must be cleaned before path deduplication.
	entries, err := Scan([]string{filepath.Join(books, "nested", "..")})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3: %+v", len(entries), entries)
	}

	byName := make(map[string]Entry)
	expectedIDs := map[string]string{
		"a.txt":  shaHex(textData),
		"b.md":   shaHex(mdData),
		"c.epub": shaHex(epubData),
	}
	for _, e := range entries {
		name := filepath.Base(e.Path)
		if !filepath.IsAbs(e.Path) || filepath.Clean(e.Path) != e.Path {
			t.Errorf("path %q is not absolute and clean", e.Path)
		}
		if name == ".hidden.txt" || name == "notes.bin" {
			t.Errorf("unexpected entry %q", e.Path)
		}
		byName[name] = e
		if want := expectedIDs[name]; want != "" && e.ID != want {
			t.Errorf("ID for %s = %s, want %s", name, e.ID, want)
		}
	}
	for name := range expectedIDs {
		if _, ok := byName[name]; !ok {
			t.Errorf("missing entry for %s", name)
		}
	}
	for _, e := range entries {
		if filepath.Base(filepath.Dir(e.Path)) == ".secret" {
			t.Errorf("hidden directory entry scanned: %s", e.Path)
		}
	}
}

func TestScanStableIDAndAddedAtPreserved(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	writeData(t, filepath.Join(books, "book.txt"), []byte("stable content\n"))

	first, err := Scan([]string{books})
	if err != nil || len(first) != 1 {
		t.Fatalf("first scan: len=%d err=%v", len(first), err)
	}
	second, err := Scan([]string{books})
	if err != nil || len(second) != 1 {
		t.Fatalf("second scan: len=%d err=%v", len(second), err)
	}
	if first[0].ID != second[0].ID {
		t.Errorf("ID changed: %s -> %s", first[0].ID, second[0].ID)
	}
	if !first[0].AddedAt.Equal(second[0].AddedAt) {
		t.Errorf("AddedAt changed: %v -> %v", first[0].AddedAt, second[0].AddedAt)
	}
	if !first[0].ModTime.Equal(second[0].ModTime) {
		t.Errorf("ModTime changed: %v -> %v", first[0].ModTime, second[0].ModTime)
	}
	if second[0].ModTime.Location() != time.UTC {
		t.Errorf("ModTime location = %v, want UTC", second[0].ModTime.Location())
	}
}

func TestScanModificationChangesIDAndRefreshesMetadata(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	path := filepath.Join(books, "book.epub")
	writeData(t, path, makeEPUB(t, "First Title", "First Author", nil))

	before, err := Scan([]string{books})
	if err != nil || len(before) != 1 {
		t.Fatalf("first scan: len=%d err=%v", len(before), err)
	}
	if before[0].Title != "First Title" || before[0].Author != "First Author" {
		t.Fatalf("unexpected metadata: %+v", before[0])
	}

	replacement := makeEPUB(t, "A Much Longer Second Title", "Second Author", nil)
	writeData(t, path, replacement)
	after, err := Scan([]string{books})
	if err != nil || len(after) != 1 {
		t.Fatalf("second scan: len=%d err=%v", len(after), err)
	}
	if after[0].ID == before[0].ID {
		t.Errorf("ID did not change after modification: %s", after[0].ID)
	}
	if want := shaHex(replacement); after[0].ID != want {
		t.Errorf("new ID = %s, want %s", after[0].ID, want)
	}
	if after[0].Title != "A Much Longer Second Title" || after[0].Author != "Second Author" {
		t.Errorf("metadata not refreshed: %+v", after[0])
	}
}

func TestScanEntriesCarryTitleAndAuthor(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	writeData(t, filepath.Join(books, "meta.epub"), makeEPUB(t, "The Title", "The Author", nil))
	writeData(t, filepath.Join(books, "plain.txt"), []byte("just text"))

	entries, err := Scan([]string{books})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
	foundEPUB, foundTXT := false, false
	for _, e := range entries {
		switch filepath.Base(e.Path) {
		case "meta.epub":
			foundEPUB = true
			if e.Title != "The Title" || e.Author != "The Author" {
				t.Errorf("EPUB metadata = title %q author %q", e.Title, e.Author)
			}
		case "plain.txt":
			foundTXT = true
			if e.Title == "" {
				t.Errorf("TXT entry has empty title")
			}
		}
	}
	if !foundEPUB || !foundTXT {
		t.Fatalf("missing expected entries: %+v", entries)
	}
}

func TestScanCoverAndIndexFile(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	cover := makePNG(t)
	writeData(t, filepath.Join(books, "covered.epub"), makeEPUB(t, "Covered", "Cover Author", cover))

	entries, err := Scan([]string{books})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	e := entries[0]
	if e.CoverPath == "" {
		t.Fatalf("CoverPath is empty; entry %+v", e)
	}
	wantCover := filepath.Join(config.DataDir(), "covers", e.ID+".png")
	if e.CoverPath != wantCover {
		t.Errorf("CoverPath = %q, want %q", e.CoverPath, wantCover)
	}
	if !filepath.IsAbs(e.CoverPath) || filepath.Dir(e.CoverPath) != filepath.Join(home, ".local", "share", "colophon", "covers") {
		t.Errorf("cover not isolated under HOME: %s", e.CoverPath)
	}
	gotCover, err := os.ReadFile(e.CoverPath)
	if err != nil {
		t.Fatalf("read cover: %v", err)
	}
	if !bytes.Equal(gotCover, cover) {
		t.Errorf("cover bytes differ from reader cover data")
	}

	indexPath := filepath.Join(home, ".local", "share", "colophon", "library", "index.json")
	if indexPath != filepath.Join(config.DataDir(), "library", "index.json") {
		t.Fatalf("config.DataDir() = %q does not use isolated HOME", config.DataDir())
	}
	info, err := os.Stat(indexPath)
	if err != nil {
		t.Fatalf("stat index: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Errorf("index mode = %o, want 644", perm)
	}
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	var raw struct {
		Version int                        `json:"version"`
		Entries map[string]json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("index is not valid JSON: %v\n%s", err, data)
	}
	if raw.Version != 1 {
		t.Errorf("index version = %d, want 1", raw.Version)
	}
	if _, ok := raw.Entries[e.Path]; !ok {
		t.Errorf("index entries missing %q", e.Path)
	}
	var stored Entry
	if err := json.Unmarshal(raw.Entries[e.Path], &stored); err != nil {
		t.Fatalf("decode stored entry: %v", err)
	}
	if stored.ID != e.ID || stored.CoverPath != e.CoverPath {
		t.Errorf("stored entry mismatch: %+v", stored)
	}
}

func TestScanMissingDirIgnored(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	writeData(t, filepath.Join(books, "present.txt"), []byte("here"))

	missing := filepath.Join(home, "NoSuchDir")
	entries, err := Scan([]string{missing, books})
	if err != nil {
		t.Fatalf("Scan with missing dir: %v", err)
	}
	if len(entries) != 1 || filepath.Base(entries[0].Path) != "present.txt" {
		t.Fatalf("unexpected entries: %+v", entries)
	}

	empty, err := Scan([]string{missing})
	if err != nil {
		t.Fatalf("Scan only missing dir: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("got %d entries for missing dir, want 0", len(empty))
	}
}

func TestScanCorruptIndexRecovered(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	writeData(t, filepath.Join(books, "book.txt"), []byte("recover me"))

	indexPath := filepath.Join(config.DataDir(), "library", "index.json")
	writeData(t, indexPath, []byte("{ definitely not valid json"))

	entries, err := Scan([]string{books})
	if err != nil {
		t.Fatalf("Scan with corrupt index: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read recovered index: %v", err)
	}
	var raw struct {
		Version int            `json:"version"`
		Entries map[string]any `json:"entries"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("recovered index is not valid JSON: %v\n%s", err, data)
	}
	if raw.Version != 1 {
		t.Errorf("version = %d, want 1", raw.Version)
	}
	if _, ok := raw.Entries[entries[0].Path]; !ok {
		t.Errorf("recovered index missing %q", entries[0].Path)
	}
}

func TestScanSkipsFilesAboveLimit(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	writeData(t, filepath.Join(books, "small.txt"), []byte("small"))

	huge := filepath.Join(books, "huge.txt")
	if err := os.MkdirAll(filepath.Dir(huge), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(huge)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxFileSize + 1); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := Scan([]string{books})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(entries) != 1 || filepath.Base(entries[0].Path) != "small.txt" {
		t.Fatalf("oversized file was not skipped: %+v", entries)
	}
}

func TestSortOrders(t *testing.T) {
	isolate(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mk := func(title, author string, added time.Time) Entry {
		return Entry{Title: title, Author: author, AddedAt: added, Path: title + ".txt"}
	}
	original := []Entry{
		mk("Gamma", "Alice", base),
		mk("alpha", "Zed", base.Add(2*time.Hour)),
		mk("Beta", "Alice", base.Add(time.Hour)),
		mk("beta", "Bob", base.Add(time.Hour)),
	}

	recent := append([]Entry(nil), original...)
	Sort(recent, "recent")
	wantRecent := []string{"alpha", "Beta", "beta", "Gamma"}
	if got := titles(recent); !equalStrings(got, wantRecent) {
		t.Errorf("recent order = %v, want %v", got, wantRecent)
	}

	byTitle := append([]Entry(nil), original...)
	Sort(byTitle, "title")
	wantTitle := []string{"alpha", "Beta", "beta", "Gamma"}
	if got := titles(byTitle); !equalStrings(got, wantTitle) {
		t.Errorf("title order = %v, want %v", got, wantTitle)
	}

	byAuthor := append([]Entry(nil), original...)
	Sort(byAuthor, "author")
	wantAuthor := []string{"Beta", "Gamma", "beta", "alpha"}
	if got := titles(byAuthor); !equalStrings(got, wantAuthor) {
		t.Errorf("author order = %v, want %v", got, wantAuthor)
	}

	unknown := append([]Entry(nil), original...)
	Sort(unknown, "something-else")
	if got := titles(unknown); !equalStrings(got, wantRecent) {
		t.Errorf("unknown sort order = %v, want recent %v", got, wantRecent)
	}
}

func titles(entries []Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Title
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDefaultDirs(t *testing.T) {
	home := isolate(t)
	books := filepath.Join(home, "Books")
	documents := filepath.Join(home, "Documents")
	downloads := filepath.Join(home, "Downloads")

	got := DefaultDirs()
	if !equalStrings(got, []string{books}) {
		t.Errorf("DefaultDirs with none existing = %v, want [%s]", got, books)
	}

	if err := os.MkdirAll(documents, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	got = DefaultDirs()
	if !equalStrings(got, []string{documents, downloads}) {
		t.Errorf("DefaultDirs with Documents and Downloads = %v", got)
	}

	if err := os.MkdirAll(books, 0o755); err != nil {
		t.Fatal(err)
	}
	got = DefaultDirs()
	if !equalStrings(got, []string{books, documents, downloads}) {
		t.Errorf("DefaultDirs with all existing = %v", got)
	}
}
