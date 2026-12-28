package opds

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testAccept = "application/atom+xml;profile=opds-catalog;kind=acquisition, application/atom+xml, application/opds+json, application/json;q=0.9"

const rootAtom = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opds="http://opds-spec.org/2010/catalog">
  <id>urn:test:root</id>
  <title>Test Catalog</title>
  <updated>2026-01-02T03:04:05Z</updated>
  <link rel="self" href="/opds" type="application/atom+xml;profile=opds-catalog;kind=acquisition"/>
  <link rel="start" href="/opds" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  <entry>
    <id>urn:test:book1</id>
    <title>Book One</title>
    <author><name>Jane Doe</name></author>
    <summary>First summary</summary>
    <updated>2026-01-03T00:00:00Z</updated>
    <link rel="http://opds-spec.org/acquisition/open-access" href="books/book1.epub" type="application/epub+zip" title="EPUB"/>
    <link rel="http://opds-spec.org/image" href="/covers/book1.jpg" type="image/jpeg"/>
  </entry>
  <entry>
    <id>urn:test:book2</id>
    <title>Book Two</title>
    <author><name>John Roe</name></author>
    <content>Second content</content>
    <updated>2026-01-04T00:00:00Z</updated>
    <link rel="acquisition" href="/books/book2.pdf" type="application/pdf"/>
  </entry>
  <entry>
    <id>urn:test:sub</id>
    <title>Sub Catalog</title>
    <updated>2026-01-05T00:00:00Z</updated>
    <link rel="subsection" href="opds/sub" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  </entry>
</feed>`

const subAtom = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <id>urn:test:sub</id>
  <title>Sub Catalog</title>
  <entry>
    <id>urn:test:book3</id>
    <title>Book Three</title>
    <author><name>Sub Author</name></author>
    <summary>Sub summary</summary>
    <updated>2026-01-06T00:00:00Z</updated>
    <link rel="http://opds-spec.org/acquisition" href="../books/book3.epub" type="application/epub+zip"/>
  </entry>
</feed>`

const jsonCatalog = `{
  "metadata": {"title": "JSON Catalog"},
  "links": [
    {"rel": "self", "href": "/opds/json", "type": "application/opds+json"}
  ],
  "navigation": [
    {"title": "All Books", "href": "all", "type": "application/opds+json"}
  ],
  "publications": [
    {
      "metadata": {"title": "JSON Book", "author": {"name": "Ada Lovelace"}},
      "links": [
        {"rel": "http://opds-spec.org/image", "href": "/covers/json.jpg", "type": "image/jpeg"},
        {"rel": "http://opds-spec.org/acquisition", "href": "books/json%20book.epub", "type": "application/epub+zip"}
      ]
    },
    {
      "metadata": {"title": "Second JSON Book", "author": [{"name": "Grace Hopper"}]},
      "links": [
        {"rel": "http://opds-spec.org/acquisition", "href": "/books/second.pdf", "type": "application/pdf"}
      ]
    }
  ]
}`

const sniffJSON = `{"metadata":{"title":"Sniffed Catalog"},"publications":[]}`

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/opds":
			if got := r.Header.Get("Accept"); got != testAccept {
				t.Errorf("Accept = %q, want %q", got, testAccept)
			}
			w.Header().Set("Content-Type", "application/atom+xml;profile=opds-catalog;kind=acquisition")
			w.Write([]byte(rootAtom))
		case "/opds/sub":
			w.Header().Set("Content-Type", "application/atom+xml")
			w.Write([]byte(subAtom))
		case "/opds/json":
			if got := r.Header.Get("Accept"); got != testAccept {
				t.Errorf("Accept = %q, want %q", got, testAccept)
			}
			w.Header().Set("Content-Type", "application/opds+json")
			w.Write([]byte(jsonCatalog))
		case "/opds/json-sniff":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte(sniffJSON))
		case "/files/disposition":
			w.Header().Set("Content-Disposition", `attachment; filename="My Book.epub"`)
			w.Header().Set("Content-Type", "application/epub+zip")
			w.Write([]byte("epub-disposition"))
		case "/files/typed":
			w.Header().Set("Content-Type", "application/epub+zip")
			w.Write([]byte("epub-typed"))
		case "/files/version":
			w.Header().Set("Content-Disposition", `attachment; filename="book.epub"`)
			w.Write([]byte("version-" + r.URL.Query().Get("v")))
		case "/files/big":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write([]byte(strings.Repeat("x", 2048)))
		case "/files/traversal":
			w.Header().Set("Content-Disposition", `attachment; filename="../../escape.epub"`)
			w.Write([]byte("escaped"))
		case "/":
			w.Header().Set("Content-Type", "text/plain")
			w.Write([]byte("root"))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestSubfeedLinkIgnoresRelatedFeeds(t *testing.T) {
	entry := Entry{Links: []Link{
		{Rel: "related", Type: "application/atom+xml;profile=opds-catalog", Href: "https://example.test/author.opds"},
		{Rel: "alternate", Type: "application/atom+xml", Href: "https://example.test/alt.opds"},
		{Rel: "http://opds-spec.org/acquisition", Type: "application/epub+zip", Href: "https://example.test/book.epub"},
	}}
	if link, ok := entry.SubfeedLink(); ok {
		t.Fatalf("SubfeedLink = %+v, want no subfeed for related/alternate links", link)
	}
	dl, ok := entry.DownloadLink()
	if !ok || dl.Href != "https://example.test/book.epub" {
		t.Fatalf("DownloadLink = %+v ok=%v, want the EPUB acquisition", dl, ok)
	}

	nav := Entry{Links: []Link{
		{Rel: "subsection", Type: "application/atom+xml;profile=opds-catalog", Href: "https://example.test/series.opds"},
	}}
	if link, ok := nav.SubfeedLink(); !ok || link.Href != "https://example.test/series.opds" {
		t.Fatalf("SubfeedLink = %+v ok=%v, want the subsection feed", link, ok)
	}

	plain := Entry{Links: []Link{
		{Type: "application/atom+xml;profile=opds-catalog", Href: "https://example.test/nav.opds"},
	}}
	if link, ok := plain.SubfeedLink(); !ok || link.Href != "https://example.test/nav.opds" {
		t.Fatalf("SubfeedLink = %+v ok=%v, want an unlabelled Atom feed", link, ok)
	}
}

func TestFetchAtom(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	c := NewClient(5 * time.Second)

	feed, err := c.Fetch(context.Background(), srv.URL+"/opds")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if feed.Title != "Test Catalog" {
		t.Errorf("Title = %q, want Test Catalog", feed.Title)
	}
	if feed.URL != srv.URL+"/opds" {
		t.Errorf("URL = %q, want %q", feed.URL, srv.URL+"/opds")
	}
	if len(feed.Links) != 2 {
		t.Fatalf("len(Links) = %d, want 2", len(feed.Links))
	}
	if feed.Links[0].Rel != "self" || feed.Links[0].Href != srv.URL+"/opds" {
		t.Errorf("Links[0] = %+v, want self at %s", feed.Links[0], srv.URL+"/opds")
	}
	if len(feed.Entries) != 3 {
		t.Fatalf("len(Entries) = %d, want 3", len(feed.Entries))
	}

	first := feed.Entries[0]
	if first.ID != "urn:test:book1" || first.Title != "Book One" || first.Author != "Jane Doe" || first.Summary != "First summary" {
		t.Errorf("first entry = %+v", first)
	}
	wantUpdated := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	if !first.Updated.Equal(wantUpdated) {
		t.Errorf("Updated = %v, want %v", first.Updated, wantUpdated)
	}
	if len(first.Links) != 2 {
		t.Fatalf("first entry links = %+v, want 2", first.Links)
	}
	if first.Links[0].Href != srv.URL+"/books/book1.epub" || first.Links[0].Title != "EPUB" {
		t.Errorf("first acquisition link = %+v", first.Links[0])
	}
	if first.Links[1].Href != srv.URL+"/covers/book1.jpg" {
		t.Errorf("first image link = %+v", first.Links[1])
	}
	dl, ok := first.DownloadLink()
	if !ok {
		t.Fatal("first DownloadLink: not found")
	}
	if dl.Href != srv.URL+"/books/book1.epub" || dl.Rel != "http://opds-spec.org/acquisition/open-access" || dl.Type != "application/epub+zip" {
		t.Errorf("first DownloadLink = %+v", dl)
	}
	if _, ok := first.SubfeedLink(); ok {
		t.Error("first SubfeedLink: unexpected link")
	}

	second := feed.Entries[1]
	if second.Title != "Book Two" || second.Author != "John Roe" || second.Summary != "Second content" {
		t.Errorf("second entry = %+v", second)
	}
	dl, ok = second.DownloadLink()
	if !ok {
		t.Fatal("second DownloadLink: not found")
	}
	if dl.Href != srv.URL+"/books/book2.pdf" || dl.Rel != "acquisition" || dl.Type != "application/pdf" {
		t.Errorf("second DownloadLink = %+v", dl)
	}
	if _, ok := second.SubfeedLink(); ok {
		t.Error("second SubfeedLink: unexpected link")
	}

	third := feed.Entries[2]
	sub, ok := third.SubfeedLink()
	if !ok {
		t.Fatal("third SubfeedLink: not found")
	}
	if sub.Href != srv.URL+"/opds/sub" || !strings.Contains(sub.Type, "atom+xml") {
		t.Errorf("third SubfeedLink = %+v", sub)
	}
	if _, ok := third.DownloadLink(); ok {
		t.Error("third DownloadLink: unexpected link")
	}

	nested, err := c.Fetch(context.Background(), srv.URL+"/opds/sub")
	if err != nil {
		t.Fatalf("Fetch sub: %v", err)
	}
	if nested.Title != "Sub Catalog" || nested.URL != srv.URL+"/opds/sub" {
		t.Errorf("nested feed = %+v", nested)
	}
	if len(nested.Entries) != 1 {
		t.Fatalf("nested entries = %d, want 1", len(nested.Entries))
	}
	nestedDL, ok := nested.Entries[0].DownloadLink()
	if !ok {
		t.Fatal("nested DownloadLink: not found")
	}
	if nestedDL.Href != srv.URL+"/books/book3.epub" {
		t.Errorf("nested DownloadLink href = %q, want %q", nestedDL.Href, srv.URL+"/books/book3.epub")
	}
}

func TestFetchJSON(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	c := NewClient(5 * time.Second)

	feed, err := c.Fetch(context.Background(), srv.URL+"/opds/json")
	if err != nil {
		t.Fatalf("Fetch JSON: %v", err)
	}
	if feed.Title != "JSON Catalog" {
		t.Errorf("Title = %q, want JSON Catalog", feed.Title)
	}
	if feed.URL != srv.URL+"/opds/json" {
		t.Errorf("URL = %q, want %q", feed.URL, srv.URL+"/opds/json")
	}
	if len(feed.Links) != 1 || feed.Links[0].Href != srv.URL+"/opds/json" {
		t.Errorf("Links = %+v", feed.Links)
	}
	if len(feed.Entries) != 3 {
		t.Fatalf("len(Entries) = %d, want 3", len(feed.Entries))
	}

	nav := feed.Entries[0]
	if nav.Title != "All Books" {
		t.Errorf("nav Title = %q, want All Books", nav.Title)
	}
	sub, ok := nav.SubfeedLink()
	if !ok {
		t.Fatal("nav SubfeedLink: not found")
	}
	if sub.Rel != "subsection" || sub.Type != "application/opds+json" || sub.Href != srv.URL+"/opds/all" {
		t.Errorf("nav SubfeedLink = %+v", sub)
	}

	pub := feed.Entries[1]
	if pub.Title != "JSON Book" || pub.Author != "Ada Lovelace" {
		t.Errorf("pub = %+v", pub)
	}
	if len(pub.Links) != 2 || pub.Links[0].Href != srv.URL+"/covers/json.jpg" {
		t.Errorf("pub links = %+v", pub.Links)
	}
	dl, ok := pub.DownloadLink()
	if !ok {
		t.Fatal("pub DownloadLink: not found")
	}
	if dl.Href != srv.URL+"/opds/books/json%20book.epub" || dl.Rel != "http://opds-spec.org/acquisition" || dl.Type != "application/epub+zip" {
		t.Errorf("pub DownloadLink = %+v", dl)
	}

	pub2 := feed.Entries[2]
	if pub2.Title != "Second JSON Book" || pub2.Author != "Grace Hopper" {
		t.Errorf("pub2 = %+v", pub2)
	}
	dl2, ok := pub2.DownloadLink()
	if !ok {
		t.Fatal("pub2 DownloadLink: not found")
	}
	if dl2.Href != srv.URL+"/books/second.pdf" {
		t.Errorf("pub2 DownloadLink href = %q", dl2.Href)
	}
}

func TestFetchJSONSniffed(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	c := NewClient(5 * time.Second)

	feed, err := c.Fetch(context.Background(), srv.URL+"/opds/json-sniff")
	if err != nil {
		t.Fatalf("Fetch sniffed JSON: %v", err)
	}
	if feed.Title != "Sniffed Catalog" {
		t.Errorf("Title = %q, want Sniffed Catalog", feed.Title)
	}
	if feed.URL != srv.URL+"/opds/json-sniff" {
		t.Errorf("URL = %q", feed.URL)
	}
}

func TestFetchStatusError(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	c := NewClient(5 * time.Second)

	_, err := c.Fetch(context.Background(), srv.URL+"/missing")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("Fetch missing err = %v, want status 404", err)
	}
}

func TestDownload(t *testing.T) {
	srv := newTestServer(t)
	defer srv.Close()
	c := NewClient(5 * time.Second)
	ctx := context.Background()
	dir := t.TempDir()

	path, err := c.Download(ctx, Link{Href: srv.URL + "/files/disposition"}, dir, 1<<20)
	if err != nil {
		t.Fatalf("Download disposition: %v", err)
	}
	if want := filepath.Join(dir, "My Book.epub"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "epub-disposition" {
		t.Errorf("content = %q, err = %v", data, err)
	}

	path, err = c.Download(ctx, Link{Href: srv.URL + "/files/typed"}, dir, 0)
	if err != nil {
		t.Fatalf("Download typed: %v", err)
	}
	if want := filepath.Join(dir, "typed.epub"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "epub-typed" {
		t.Errorf("content = %q, err = %v", data, err)
	}

	path, err = c.Download(ctx, Link{Href: srv.URL + "/files/version?v=1"}, dir, 0)
	if err != nil {
		t.Fatalf("Download version 1: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "version-1" {
		t.Errorf("version 1 content = %q, err = %v", data, err)
	}
	path, err = c.Download(ctx, Link{Href: srv.URL + "/files/version?v=2"}, dir, 0)
	if err != nil {
		t.Fatalf("Download version 2: %v", err)
	}
	if want := filepath.Join(dir, "book.epub"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "version-2" {
		t.Errorf("version 2 content = %q, err = %v", data, err)
	}

	path, err = c.Download(ctx, Link{Href: srv.URL + "/files/traversal"}, dir, 0)
	if err != nil {
		t.Fatalf("Download traversal: %v", err)
	}
	if want := filepath.Join(dir, "escape.epub"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	escapePath := filepath.Join(filepath.Dir(dir), "escape.epub")
	if _, err := os.Stat(escapePath); !os.IsNotExist(err) {
		t.Errorf("file escaped destDir: stat %s = %v", escapePath, err)
	}

	if _, err := c.Download(ctx, Link{Href: srv.URL + "/"}, dir, 0); err == nil {
		t.Fatal("Download empty filename: expected error")
	}

	limitDir := t.TempDir()
	if _, err := c.Download(ctx, Link{Href: srv.URL + "/files/big"}, limitDir, 1024); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("Download over limit err = %v, want exceeds error", err)
	}
	left, err := os.ReadDir(limitDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(left) != 0 {
		t.Fatalf("limit failure left files behind: %v", left)
	}

	path, err = c.Download(ctx, Link{Href: srv.URL + "/files/big"}, limitDir, 2048)
	if err != nil {
		t.Fatalf("Download exact limit: %v", err)
	}
	if want := filepath.Join(limitDir, "big"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 2048 {
		t.Errorf("big size stat = %v, err = %v", info, err)
	}

	if _, err := c.Download(ctx, Link{Href: srv.URL + "/missing"}, dir, 0); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("Download missing err = %v, want status 404", err)
	}
}

func TestEntryDownloadLink(t *testing.T) {
	cases := []struct {
		name     string
		links    []Link
		wantHref string
		wantOK   bool
	}{
		{
			name: "prefers acquisition epub over earlier links",
			links: []Link{
				{Rel: "http://opds-spec.org/image", Href: "/cover.jpg", Type: "image/jpeg"},
				{Rel: "http://opds-spec.org/acquisition", Href: "/book.pdf", Type: "application/pdf"},
				{Rel: "http://opds-spec.org/acquisition/open-access", Href: "/book.epub", Type: "application/epub+zip"},
			},
			wantHref: "/book.epub",
			wantOK:   true,
		},
		{
			name: "plain acquisition epub",
			links: []Link{
				{Rel: "acquisition", Href: "/plain.epub", Type: "application/epub+zip"},
			},
			wantHref: "/plain.epub",
			wantOK:   true,
		},
		{
			name: "epub without acquisition rel beats acquisition pdf",
			links: []Link{
				{Rel: "http://opds-spec.org/acquisition", Href: "/book.pdf", Type: "application/pdf"},
				{Rel: "alternate", Href: "/book.epub", Type: "application/epub+zip"},
			},
			wantHref: "/book.epub",
			wantOK:   true,
		},
		{
			name: "any acquisition link",
			links: []Link{
				{Rel: "http://opds-spec.org/image", Href: "/cover.jpg", Type: "image/jpeg"},
				{Rel: "http://opds-spec.org/acquisition", Href: "/book.pdf", Type: "application/pdf"},
			},
			wantHref: "/book.pdf",
			wantOK:   true,
		},
		{
			name: "none",
			links: []Link{
				{Rel: "http://opds-spec.org/image", Href: "/cover.jpg", Type: "image/jpeg"},
			},
			wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := (Entry{Links: tc.links}).DownloadLink()
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if ok && got.Href != tc.wantHref {
				t.Fatalf("href = %q, want %q", got.Href, tc.wantHref)
			}
		})
	}
}

func TestEntrySubfeedLink(t *testing.T) {
	cases := []struct {
		name     string
		links    []Link
		wantHref string
		wantOK   bool
	}{
		{
			name: "atom navigation link",
			links: []Link{
				{Rel: "http://opds-spec.org/acquisition", Href: "/book.epub", Type: "application/epub+zip"},
				{Rel: "subsection", Href: "/sub", Type: "application/atom+xml;profile=opds-catalog"},
			},
			wantHref: "/sub",
			wantOK:   true,
		},
		{
			name: "opds json link",
			links: []Link{
				{Rel: "subsection", Href: "/json", Type: "application/opds+json"},
			},
			wantHref: "/json",
			wantOK:   true,
		},
		{
			name: "subsection rel without feed type",
			links: []Link{
				{Rel: "subsection", Href: "/sub"},
			},
			wantHref: "/sub",
			wantOK:   true,
		},
		{
			name: "acquisition atom link is excluded",
			links: []Link{
				{Rel: "http://opds-spec.org/acquisition", Href: "/book.epub", Type: "application/atom+xml"},
			},
			wantOK: false,
		},
		{
			name: "none",
			links: []Link{
				{Rel: "http://opds-spec.org/image", Href: "/cover.jpg", Type: "image/jpeg"},
			},
			wantOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := (Entry{Links: tc.links}).SubfeedLink()
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if ok && got.Href != tc.wantHref {
				t.Fatalf("href = %q, want %q", got.Href, tc.wantHref)
			}
		})
	}
}
