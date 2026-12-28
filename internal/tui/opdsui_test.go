package tui

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/opds"
)

func opdsTestEPUB(t *testing.T, text string) []byte {
	t.Helper()
	return makeEPUB(t, map[string]string{
		"c1": `<html><head><title>Chapter One</title></head><body><h1>Chapter One</h1><p>` + text + `</p></body></html>`,
	}, []string{"c1"})
}

const opdsRootAtom = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:opds="http://opds-spec.org/2010/catalog">
  <id>urn:test:root</id>
  <title>Test Catalog</title>
  <updated>2026-01-02T03:04:05Z</updated>
  <entry>
    <id>urn:test:sub</id>
    <title>Sub Catalog</title>
    <updated>2026-01-05T00:00:00Z</updated>
    <link rel="subsection" href="/sub" type="application/atom+xml;profile=opds-catalog;kind=navigation"/>
  </entry>
  <entry>
    <id>urn:test:one</id>
    <title>Book One</title>
    <author><name>Jane Doe</name></author>
    <summary>First summary</summary>
    <updated>2026-01-03T00:00:00Z</updated>
    <link rel="http://opds-spec.org/acquisition/open-access" href="/books/one.epub" type="application/epub+zip"/>
  </entry>
  <entry>
    <id>urn:test:nolink</id>
    <title>No Link</title>
    <updated>2026-01-04T00:00:00Z</updated>
  </entry>
</feed>`

const opdsSubAtom = `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <id>urn:test:sub</id>
  <title>Sub Catalog</title>
  <entry>
    <id>urn:test:subbook</id>
    <title>Sub Book</title>
    <author><name>Sub Author</name></author>
    <summary>Sub summary</summary>
    <updated>2026-01-06T00:00:00Z</updated>
    <link rel="related" href="/feeds/author.opds" type="application/atom+xml;profile=opds-catalog"/>
    <link rel="http://opds-spec.org/acquisition" href="/books/sub.epub" type="application/epub+zip"/>
  </entry>
</feed>`

func newOPDSTestServer(t *testing.T, epubOne, epubSub []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/root":
			w.Header().Set("Content-Type", "application/atom+xml;profile=opds-catalog;kind=acquisition")
			_, _ = w.Write([]byte(opdsRootAtom))
		case "/sub":
			w.Header().Set("Content-Type", "application/atom+xml")
			_, _ = w.Write([]byte(opdsSubAtom))
		case "/books/one.epub":
			w.Header().Set("Content-Type", "application/epub+zip")
			w.Header().Set("Content-Disposition", `attachment; filename="one.epub"`)
			_, _ = w.Write(epubOne)
		case "/books/sub.epub":
			w.Header().Set("Content-Type", "application/epub+zip")
			_, _ = w.Write(epubSub)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOPDSCatalogFeedSubfeedAndDownload(t *testing.T) {
	isolateHome(t)
	epubOne := opdsTestEPUB(t, "Hello from OPDS.")
	epubSub := opdsTestEPUB(t, "Sub book text.")
	srv := newOPDSTestServer(t, epubOne, epubSub)

	if err := config.SaveCatalogs([]config.Catalog{{Name: "Test Catalog", URL: srv.URL + "/root"}}); err != nil {
		t.Fatalf("SaveCatalogs: %v", err)
	}
	downloadDir := t.TempDir()
	client := &opds.Client{HTTP: srv.Client()}
	m := newOPDSModel(client, config.DefaultPreferences(), downloadDir)
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(opdsModel)

	// Catalog list screen.
	view := m.render()
	assertContains(t, view, "OPDS Catalogs")
	assertContains(t, view, "Test Catalog")
	assertContains(t, view, srv.URL+"/root")
	assertContains(t, view, "tab sources")
	assertContains(t, view, "add catalog")
	assertFits(t, view, 80, 24)

	// Enter opens the catalog feed and shows a loading state first.
	next, cmd := m.Update(enterKey)
	m = next.(opdsModel)
	if cmd == nil {
		t.Fatal("catalog enter returned no command")
	}
	if !m.loading {
		t.Fatal("feed fetch did not set loading")
	}
	assertContains(t, m.render(), "Loading feed")
	m = runCmd(m, cmd).(opdsModel)
	if m.loading || m.err != nil {
		t.Fatalf("feed load: loading=%v err=%v", m.loading, m.err)
	}
	view = m.render()
	assertContains(t, view, "Test Catalog")
	assertContains(t, view, "Sub Catalog")
	assertContains(t, view, "Book One")
	assertContains(t, view, "First summary")
	assertContains(t, view, "↓")
	assertSelected(t, view, "Sub Catalog")
	assertFits(t, view, 80, 24)

	// Enter on a subfeed pushes and fetches it.
	next, cmd = m.Update(enterKey)
	m = next.(opdsModel)
	if len(m.stack) != 2 {
		t.Fatalf("stack depth = %d after subfeed enter, want 2", len(m.stack))
	}
	m = runCmd(m, cmd).(opdsModel)
	view = m.render()
	assertContains(t, view, "Sub Book")
	assertContains(t, view, "Sub Author")
	assertFits(t, view, 80, 24)

	// Back pops to the previous feed with its cursor restored.
	next, _ = m.Update(runeKey("b"))
	m = next.(opdsModel)
	if len(m.stack) != 1 {
		t.Fatalf("stack depth = %d after back, want 1", len(m.stack))
	}
	assertSelected(t, m.render(), "Sub Catalog")
	assertContains(t, m.render(), "Book One")

	// Entries without a link report a status.
	m = send(m, runeKey("G")).(opdsModel)
	next, cmd = m.Update(enterKey)
	m = next.(opdsModel)
	if cmd != nil {
		t.Fatal("an entry without a link started a command")
	}
	assertContains(t, m.render(), "no download or subfeed link")

	// Move to Book One and download it.
	m = send(m, tea.KeyPressMsg{Code: tea.KeyUp}).(opdsModel)
	assertSelected(t, m.render(), "Book One")
	next, cmd = m.Update(enterKey)
	m = next.(opdsModel)
	if !strings.Contains(m.render(), "Downloading") {
		t.Fatal("download did not show a Downloading status")
	}
	if cmd == nil {
		t.Fatal("download enter returned no command")
	}
	dlMsg, ok := cmd().(OpenBookMsg)
	if !ok {
		t.Fatal("download did not return an OpenBookMsg")
	}
	if dlMsg.Err != nil {
		t.Fatalf("download/open error: %v", dlMsg.Err)
	}
	if dlMsg.Content == nil || dlMsg.Content.TotalLines() == 0 {
		t.Fatal("downloaded book has no parsed content")
	}
	sum := sha256.Sum256(epubOne)
	wantID := hex.EncodeToString(sum[:])
	if dlMsg.BookHash != wantID {
		t.Fatalf("book hash = %q, want %q", dlMsg.BookHash, wantID)
	}
	wantPath := filepath.Join(downloadDir, "one.epub")
	if dlMsg.BookPath != wantPath {
		t.Fatalf("book path = %q, want %q", dlMsg.BookPath, wantPath)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("downloaded file missing: %v", err)
	}
	if dlMsg.Origin != screenOPDS {
		t.Fatalf("open origin = %v, want screenOPDS", dlMsg.Origin)
	}

	// Frame layout fits at every supported size.
	for _, size := range []struct{ w, h int }{{20, 8}, {40, 14}, {80, 24}} {
		m = send(m, tea.WindowSizeMsg{Width: size.w, Height: size.h}).(opdsModel)
		assertFits(t, m.render(), size.w, size.h)
	}
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(opdsModel)
	m = send(m, runeKey("a")).(opdsModel)
	assertFits(t, m.render(), 80, 24)
}

func TestOPDSEntryWithRelatedNavigationLinksDownloadsOnEnter(t *testing.T) {
	isolateHome(t)
	epubSub := opdsTestEPUB(t, "Related link book.")
	srv := newOPDSTestServer(t, opdsTestEPUB(t, "Other book."), epubSub)
	if err := config.SaveCatalogs([]config.Catalog{{Name: "Test Catalog", URL: srv.URL + "/root"}}); err != nil {
		t.Fatalf("SaveCatalogs: %v", err)
	}
	downloadDir := t.TempDir()
	m := newOPDSModel(&opds.Client{HTTP: srv.Client()}, config.DefaultPreferences(), downloadDir)
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(opdsModel)
	next, cmd := m.Update(enterKey) // enter catalog
	m = next.(opdsModel)
	m = runCmd(m, cmd).(opdsModel)
	next, cmd = m.Update(enterKey) // enter Sub Catalog subfeed
	m = next.(opdsModel)
	m = runCmd(m, cmd).(opdsModel)
	assertContains(t, m.render(), "↓ Sub Book")
	next, cmd = m.Update(enterKey)
	m = next.(opdsModel)
	if cmd == nil {
		t.Fatal("Sub Book enter returned no command")
	}
	msg, ok := cmd().(OpenBookMsg)
	if !ok || msg.Err != nil {
		t.Fatalf("Sub Book enter = %+v, want a downloaded OpenBookMsg", msg)
	}
	if msg.Content == nil || msg.Content.TotalLines() == 0 {
		t.Fatal("downloaded book has no readable content")
	}
	if want := filepath.Join(downloadDir, "sub.epub"); msg.BookPath != want {
		t.Fatalf("book path = %q, want %q", msg.BookPath, want)
	}
}

func TestOPDSErrorReloadAndBack(t *testing.T) {
	isolateHome(t)
	var failing atomic.Bool
	failing.Store(true)
	epub := opdsTestEPUB(t, "Recovered text.")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/flaky":
			if failing.Load() {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/atom+xml;profile=opds-catalog;kind=acquisition")
			_, _ = w.Write([]byte(opdsRootAtom))
		case "/books/one.epub":
			_, _ = w.Write(epub)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	if err := config.SaveCatalogs([]config.Catalog{{Name: "Flaky Catalog", URL: srv.URL + "/flaky"}}); err != nil {
		t.Fatalf("SaveCatalogs: %v", err)
	}
	m := newOPDSModel(&opds.Client{HTTP: srv.Client()}, config.DefaultPreferences(), t.TempDir())
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(opdsModel)
	if !strings.Contains(m.render(), "Flaky Catalog") {
		t.Fatal("catalog list does not show the saved catalog")
	}
	next, cmd := m.Update(enterKey)
	m = next.(opdsModel)
	if !m.loading {
		t.Fatal("fetch did not set loading")
	}
	assertContains(t, m.render(), "Loading feed")
	m = runCmd(m, cmd).(opdsModel)
	if m.err == nil {
		t.Fatal("failed fetch did not set an error")
	}
	view := m.render()
	assertContains(t, view, "Could not load this feed")
	assertContains(t, view, "Press r to retry")
	assertFits(t, view, 80, 24)

	// r reloads the current feed.
	failing.Store(false)
	next, cmd = m.Update(runeKey("r"))
	m = next.(opdsModel)
	if !m.loading {
		t.Fatal("reload did not show loading")
	}
	if cmd == nil {
		t.Fatal("reload returned no command")
	}
	m = runCmd(m, cmd).(opdsModel)
	if m.err != nil {
		t.Fatalf("reload error: %v", m.err)
	}
	assertContains(t, m.render(), "Book One")

	// esc returns to the catalog list.
	next, _ = m.Update(escKey)
	m = next.(opdsModel)
	if len(m.stack) != 0 {
		t.Fatalf("stack depth = %d after esc, want catalog list", len(m.stack))
	}
	assertContains(t, m.render(), "Flaky Catalog")

	// escape on the catalog list stays on the screen.
	next, _ = m.Update(escKey)
	m = next.(opdsModel)
	assertContains(t, m.render(), "Flaky Catalog")
}

func TestOPDSAddAndRemoveCatalogPersist(t *testing.T) {
	isolateHome(t)
	before, err := config.LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs: %v", err)
	}
	m := newOPDSModel(nil, config.DefaultPreferences(), t.TempDir())
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(opdsModel)

	// Add a catalog by URL; the name defaults to the host.
	m = send(m, runeKey("a")).(opdsModel)
	if !m.addMode {
		t.Fatal("a did not open the add-catalog prompt")
	}
	m = send(m, pasteKey("https://example.org/opds")).(opdsModel)
	next, cmd := m.Update(enterKey)
	m = next.(opdsModel)
	if cmd != nil {
		t.Fatal("adding a catalog returned an unexpected command")
	}
	if m.addMode {
		t.Fatal("valid catalog did not close the prompt")
	}
	catalogs, err := config.LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs after add: %v", err)
	}
	found := false
	for _, c := range catalogs {
		if c.URL == "https://example.org/opds" && c.Name == "example.org" {
			found = true
		}
	}
	if !found || len(catalogs) != len(before)+1 {
		t.Fatalf("catalogs after add = %+v, want added example.org", catalogs)
	}
	view := m.render()
	assertContains(t, view, "example.org")
	assertContains(t, view, "https://example.org/opds")
	assertFits(t, view, 80, 24)

	// An invalid URL is rejected without saving.
	m = send(m, runeKey("a")).(opdsModel)
	m = send(m, pasteKey("not a url")).(opdsModel)
	next, _ = m.Update(enterKey)
	m = next.(opdsModel)
	if !m.addMode {
		t.Fatal("invalid catalog URL closed the prompt")
	}
	assertContains(t, m.render(), "valid http")
	afterBad, err := config.LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs after invalid: %v", err)
	}
	if len(afterBad) != len(catalogs) {
		t.Fatalf("invalid URL changed the catalog list: %+v", afterBad)
	}
	m = send(m, escKey).(opdsModel)
	if m.addMode {
		t.Fatal("esc did not close the add-catalog prompt")
	}

	// x removes the selected catalog and saves.
	if m.cursor != len(m.catalogs)-1 {
		t.Fatalf("cursor = %d, want the newly added catalog selected at %d", m.cursor, len(m.catalogs)-1)
	}
	next, _ = m.Update(runeKey("x"))
	m = next.(opdsModel)
	afterRemove, err := config.LoadCatalogs()
	if err != nil {
		t.Fatalf("LoadCatalogs after remove: %v", err)
	}
	if len(afterRemove) != len(before) {
		t.Fatalf("catalogs after remove = %+v, want original count %d", afterRemove, len(before))
	}
	for _, c := range afterRemove {
		if c.URL == "https://example.org/opds" {
			t.Fatalf("removed catalog still saved: %+v", afterRemove)
		}
	}
	assertNotContains(t, m.render(), "https://example.org/opds")
	assertFits(t, m.render(), 80, 24)
}

func TestOPDSDownloadDirDefaultsFromPreferences(t *testing.T) {
	isolateHome(t)
	prefs := config.DefaultPreferences()
	prefs.LibraryDirs = []string{"/first/books", "/second/books"}
	m := newOPDSModel(nil, prefs, "")
	if m.downloadDir != "/first/books" {
		t.Fatalf("downloadDir = %q, want first LibraryDirs entry", m.downloadDir)
	}
	m = newOPDSModel(nil, prefs, "/override")
	if m.downloadDir != "/override" {
		t.Fatalf("downloadDir = %q, want explicit override", m.downloadDir)
	}
}

func TestOPDSSettingsKeyAndAddPromptGuard(t *testing.T) {
	isolateHome(t)
	prefs := config.DefaultPreferences()
	app := &App{
		screen: screenOPDS,
		opds:   newOPDSModel(nil, prefs, t.TempDir()),
		prefs:  prefs,
		cfg:    &config.Config{},
		width:  80,
		height: 24,
	}
	app.Update(runeKey("S"))
	if app.screen != screenSettings || app.settingsOrigin != screenOPDS {
		t.Fatalf("screen = %v origin = %v, want settings from opds", app.screen, app.settingsOrigin)
	}
	next, cmd := app.Update(escKey)
	app = next.(*App)
	if cmd == nil {
		t.Fatal("settings cancel returned no command")
	}
	runCmd(app, cmd)
	if app.screen != screenOPDS {
		t.Fatalf("screen = %v after settings close, want opds", app.screen)
	}

	// In the add-catalog prompt S is typed into the URL field.
	app.Update(runeKey("a"))
	app.Update(runeKey("S"))
	if app.screen != screenOPDS {
		t.Fatalf("S in the add-catalog prompt changed screen to %v", app.screen)
	}
	if got := app.opds.(opdsModel).addInput.Value(); got != "S" {
		t.Fatalf("add-catalog input = %q, want typed S", got)
	}
}

func TestOPDSAppIntegrationDownloadAndOpen(t *testing.T) {
	isolateHome(t)
	epubOne := opdsTestEPUB(t, "App OPDS text.")
	epubSub := opdsTestEPUB(t, "Sub book.")
	srv := newOPDSTestServer(t, epubOne, epubSub)
	if err := config.SaveCatalogs([]config.Catalog{{Name: "Test Catalog", URL: srv.URL + "/root"}}); err != nil {
		t.Fatalf("SaveCatalogs: %v", err)
	}
	if err := (&config.Config{Token: "token"}).Save(); err != nil {
		t.Fatalf("save config: %v", err)
	}
	dir := t.TempDir()
	app, err := NewAppWithOptions(StartOptions{LibraryDir: dir})
	if err != nil {
		t.Fatalf("NewAppWithOptions: %v", err)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// shelf -> library -> OPDS
	next, cmd := app.Update(tabKey)
	app = next.(*App)
	_, _ = app.Update(cmd())
	if app.screen != screenLibrary {
		t.Fatalf("screen = %v, want library", app.screen)
	}
	next, cmd = app.Update(tabKey)
	app = next.(*App)
	_, _ = app.Update(cmd())
	if app.screen != screenOPDS {
		t.Fatalf("screen = %v, want opds", app.screen)
	}
	assertContains(t, app.render(), "Test Catalog")
	assertFits(t, app.render(), 80, 24)

	// Enter catalog -> feed -> Book One -> download and open.
	next, cmd = app.Update(enterKey)
	app = next.(*App)
	if cmd == nil {
		t.Fatal("catalog enter returned no command")
	}
	next, _ = app.Update(cmd())
	app = next.(*App)
	assertContains(t, app.render(), "Book One")
	app.Update(downKey)
	next, cmd = app.Update(enterKey)
	app = next.(*App)
	if cmd == nil {
		t.Fatal("download enter returned no command")
	}
	openMsg, ok := cmd().(OpenBookMsg)
	if !ok || openMsg.Err != nil {
		t.Fatalf("download message = %+v", openMsg)
	}
	next, _ = app.Update(openMsg)
	app = next.(*App)
	if app.screen != screenReader {
		t.Fatalf("screen = %v after OPDS download, want reader", app.screen)
	}
	assertContains(t, app.render(), "App OPDS text.")
	assertFits(t, app.render(), 80, 24)

	// Leaving the reader returns to the OPDS catalog, where the download began.
	next, leaveCmd := app.Update(runeKey("q"))
	app = next.(*App)
	if leaveCmd == nil {
		t.Fatal("reader q returned no command")
	}
	left, ok := leaveCmd().(readerLeftMsg)
	if !ok {
		t.Fatalf("leave message = %T, want readerLeftMsg", leaveCmd())
	}
	next, _ = app.Update(left)
	app = next.(*App)
	if app.screen != screenOPDS {
		t.Fatalf("screen = %v after leaving OPDS book, want OPDS", app.screen)
	}

	// Switching to the shelf rescans it, so the download appears there.
	next, cmd = app.Update(runeKey("1"))
	app = next.(*App)
	if cmd == nil {
		t.Fatal("opds key 1 returned no command")
	}
	next, loadCmd := app.Update(cmd())
	app = next.(*App)
	if app.screen != screenShelf {
		t.Fatalf("screen = %v after switching from OPDS to shelf, want shelf", app.screen)
	}
	if loadCmd != nil {
		next, _ = app.Update(loadCmd())
		app = next.(*App)
	}
	sm := app.shelf.(shelfModel)
	if len(sm.entries) != 1 || filepath.Base(sm.entries[0].Path) != "one.epub" {
		t.Fatalf("shelf entries after OPDS download = %+v", sm.entries)
	}
	assertContains(t, app.render(), "one")
	assertFits(t, app.render(), 80, 24)
}
