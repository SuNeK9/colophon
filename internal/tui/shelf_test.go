package tui

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/library"
	"github.com/aliefe04/colophon/internal/reader"
)

var tabKey = tea.KeyPressMsg{Code: tea.KeyTab}
var escKey = tea.KeyPressMsg{Code: tea.KeyEsc}

func writeShelfBook(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func writeShelfPNG(t *testing.T, path string) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 6))
	img.Set(0, 0, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	img.Set(1, 1, color.RGBA{R: 40, G: 200, B: 40, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	return path
}

func loadTestShelf(t *testing.T, dirs []string, prefs config.Preferences, width, height int) shelfModel {
	t.Helper()
	m := newShelfModel(dirs, prefs)
	m = send(m, tea.WindowSizeMsg{Width: width, Height: height}).(shelfModel)
	if cmd := m.Init(); cmd != nil {
		m = runCmd(m, cmd).(shelfModel)
	}
	return m
}

func TestShelfLoadsNavigatesAndCompacts(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeShelfBook(t, dir, "Alpha.txt", "Alpha first line.\n\nAlpha body.")
	writeShelfBook(t, dir, "Beta.md", "# Beta\n\nBeta body.")
	writeShelfBook(t, dir, "Gamma.txt", "Gamma text.\n")

	prefs := config.DefaultPreferences()
	prefs.LibrarySort = "title"
	m := loadTestShelf(t, []string{dir}, prefs, 80, 24)
	if len(m.entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(m.entries))
	}
	view := m.render()
	assertContains(t, view, "Alpha")
	assertContains(t, view, "Beta")
	assertContains(t, view, "Gamma")
	assertSelected(t, view, "Alpha")
	assertFits(t, view, 80, 24)

	m = send(m, downKey).(shelfModel)
	assertSelected(t, m.render(), "Beta")
	m = send(m, runeKey("G")).(shelfModel)
	assertSelected(t, m.render(), "Gamma")
	m = send(m, runeKey("g")).(shelfModel)
	assertSelected(t, m.render(), "Alpha")
	m = send(m, tea.KeyPressMsg{Code: tea.KeyPgDown}).(shelfModel)
	assertSelected(t, m.render(), "Gamma")
	m = send(m, tea.KeyPressMsg{Code: tea.KeyPgUp}).(shelfModel)
	assertSelected(t, m.render(), "Alpha")

	for _, size := range []struct{ w, h int }{{20, 8}, {40, 14}, {44, 14}, {80, 24}} {
		mm := send(m, tea.WindowSizeMsg{Width: size.w, Height: size.h}).(shelfModel)
		assertFits(t, mm.render(), size.w, size.h)
		assertContains(t, mm.render(), "Alpha")
	}
	compact := send(m, tea.WindowSizeMsg{Width: 44, Height: 14}).(shelfModel)
	if !compact.compact(44) {
		t.Fatal("width below 50 did not use compact rows")
	}
	assertSelected(t, compact.render(), "Alpha")
}

func TestShelfFilterSortRescanAndProgress(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeShelfBook(t, dir, "Alpha.txt", "Alpha first line.\n\nAlpha body.")
	writeShelfBook(t, dir, "Beta.md", "# Beta\n\nBeta body.")
	writeShelfBook(t, dir, "Gamma.txt", "Gamma text.\n")

	prefs := config.DefaultPreferences()
	m := loadTestShelf(t, []string{dir}, prefs, 80, 24)

	// Sort cycles recent -> title -> author -> recent.
	if m.sortOrder != "recent" {
		t.Fatalf("initial sort = %q, want recent", m.sortOrder)
	}
	m = send(m, runeKey("s")).(shelfModel)
	if m.sortOrder != "title" {
		t.Fatalf("sort = %q, want title", m.sortOrder)
	}
	assertRowOrder(t, m.render(), "Alpha", "Beta", "Gamma")
	m = send(m, runeKey("s")).(shelfModel)
	if m.sortOrder != "author" {
		t.Fatalf("sort = %q, want author", m.sortOrder)
	}
	m = send(m, runeKey("s")).(shelfModel)
	if m.sortOrder != "recent" {
		t.Fatalf("sort = %q, want recent", m.sortOrder)
	}

	// Filter typing, paste, backspace, confirm and cancel.
	m = send(m, runeKey("s")).(shelfModel) // title order for stable checks
	m = send(m, runeKey("/"), pasteKey("bet")).(shelfModel)
	assertContains(t, m.render(), "Beta")
	assertNotContains(t, m.render(), "Alpha")
	m = send(m, backspaceKey).(shelfModel)
	assertContains(t, m.render(), "Beta")
	m = send(m, runeKey("x")).(shelfModel)
	assertContains(t, m.render(), "No books match")
	m = send(m, backspaceKey).(shelfModel)
	assertContains(t, m.render(), "Beta")
	m = send(m, enterKey).(shelfModel)
	if m.filterMode {
		t.Fatal("enter did not confirm the filter")
	}
	assertNotContains(t, m.render(), "Alpha")
	m = send(m, runeKey("/"), pasteKey("alp")).(shelfModel)
	m = send(m, escKey).(shelfModel)
	if m.filterMode || m.filter != "" {
		t.Fatalf("esc did not cancel the filter: mode=%v filter=%q", m.filterMode, m.filter)
	}
	assertContains(t, m.render(), "Alpha")
	assertContains(t, m.render(), "Beta")

	// Saved position percent is shown and refreshed on rescan.
	alpha := m.entries[0]
	if err := reader.SavePosition(&reader.Position{BookHash: alpha.ID, ChapterIndex: 0, LineOffset: 1, Percent: 42}); err != nil {
		t.Fatalf("save position: %v", err)
	}
	next, cmd := m.Update(runeKey("r"))
	m = next.(shelfModel)
	if cmd == nil {
		t.Fatal("rescan returned no command")
	}
	m = runCmd(m, cmd).(shelfModel)
	assertContains(t, m.render(), "42%")

	// New files appear after rescan.
	writeShelfBook(t, dir, "Delta.txt", "Delta text.\n")
	next, cmd = m.Update(runeKey("r"))
	m = next.(shelfModel)
	m = runCmd(m, cmd).(shelfModel)
	assertContains(t, m.render(), "Delta")
	assertFits(t, m.render(), 80, 24)
}

func TestShelfEmptyStateNamesDirsAndActions(t *testing.T) {
	isolateHome(t)
	dir := filepath.Join(t.TempDir(), "EmptyShelf")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	m := loadTestShelf(t, []string{dir}, config.DefaultPreferences(), 240, 24)
	view := m.render()
	assertContains(t, view, dir)
	assertContains(t, view, "Press a to add a folder")
	assertContains(t, view, "1-3 to switch sources")
	assertContains(t, view, "colophon book.epub")
	assertFits(t, view, 240, 24)
	assertContains(t, view, "tab sources")
	assertContains(t, view, "S settings")

	small := send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(shelfModel)
	assertFits(t, small.render(), 80, 24)
}

func TestShelfEnterReturnsOpenBookMsgWithSavedPosition(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeShelfBook(t, dir, "Alpha.txt", "Alpha line one.\n\nSecond paragraph here.\n\nThird paragraph.")
	prefs := config.DefaultPreferences()
	prefs.LibrarySort = "title"
	m := loadTestShelf(t, []string{dir}, prefs, 80, 24)
	if len(m.entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(m.entries))
	}
	entry := m.entries[0]
	if err := reader.SavePosition(&reader.Position{BookHash: entry.ID, ChapterIndex: 0, LineOffset: 1, Percent: 42}); err != nil {
		t.Fatalf("save position: %v", err)
	}
	m = send(m, shelfLoadedMsg{entries: m.entries, err: nil}).(shelfModel)
	assertContains(t, m.render(), "42%")

	next, cmd := m.Update(enterKey)
	m = next.(shelfModel)
	if cmd == nil {
		t.Fatal("enter returned no command")
	}
	msg, ok := cmd().(OpenBookMsg)
	if !ok {
		t.Fatal("enter did not return an OpenBookMsg")
	}
	if msg.Err != nil {
		t.Fatalf("open error: %v", msg.Err)
	}
	if msg.Content == nil || msg.Content.TotalLines() == 0 {
		t.Fatal("open returned no parsed content")
	}
	if msg.BookHash != entry.ID || msg.BookTitle != entry.Title || msg.BookAuthor != entry.Author || msg.BookPath != entry.Path {
		t.Fatalf("open message = %+v, want entry %+v", msg, entry)
	}
	if msg.Position == nil || msg.Position.LineOffset != 1 {
		t.Fatalf("position = %+v, want line offset 1", msg.Position)
	}
	if msg.PositionSavedAt.IsZero() {
		t.Fatal("saved position time is missing")
	}
	if msg.Sync != nil || msg.Cloud != nil {
		t.Fatal("a local book must open without a Cloud link")
	}
}

func TestShelfOpenFailureSetsErrorStatus(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	path := writeShelfBook(t, dir, "Broken.txt", "Some text.\n")
	prefs := config.DefaultPreferences()
	m := loadTestShelf(t, []string{dir}, prefs, 80, 24)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	_, cmd := m.Update(enterKey)
	if cmd == nil {
		t.Fatal("enter returned no command")
	}
	errMsg, ok := cmd().(OpenBookMsg)
	if !ok || errMsg.Err == nil {
		t.Fatalf("open of removed file did not report an error: %+v", errMsg)
	}
	app := &App{screen: screenShelf, shelf: m, prefs: prefs, width: 80, height: 24}
	app.Update(errMsg)
	assertContains(t, app.render(), "Open failed")
	assertFits(t, app.render(), 80, 24)
}

func TestShelfCoverImagesInAppView(t *testing.T) {
	isolateHome(t)
	coverDir := t.TempDir()
	coverPath := writeShelfPNG(t, filepath.Join(coverDir, "cover.png"))
	prefs := config.DefaultPreferences()
	m := newShelfModel([]string{coverDir}, prefs)
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24}).(shelfModel)
	m = send(m, shelfLoadedMsg{entries: []library.Entry{{
		ID: "cover-id", Path: filepath.Join(coverDir, "Covered.epub"), Title: "Covered", Author: "Ann Author", Format: "EPUB", CoverPath: coverPath,
	}}}).(shelfModel)
	app := &App{screen: screenShelf, shelf: m, prefs: prefs, width: 80, height: 24}

	view := app.View()
	if len(view.Images) != 1 {
		t.Fatalf("shelf view has %d images, want 1", len(view.Images))
	}
	img := view.Images[0]
	if img.Image == nil || img.Key == "" || img.Width != shelfCoverWidth || img.Height != shelfCoverHeight {
		t.Fatalf("cover image = %+v", img)
	}
	if img.X != 2 || img.Y != shelfHeaderRows || img.Fit != tea.FitContain || img.Clip == nil {
		t.Fatalf("cover placement = X %d Y %d fit %v clip %v", img.X, img.Y, img.Fit, img.Clip)
	}
	if img.Clip.Min.Y < shelfHeaderRows || img.Clip.Max.Y > 24-shelfFooterRows {
		t.Fatalf("cover clip %v leaves the shelf body", *img.Clip)
	}
	assertContains(t, app.render(), "Covered")
	assertFits(t, app.render(), 80, 24)

	// The filter prompt hides covers.
	m = send(m, runeKey("/")).(shelfModel)
	app.shelf = m
	if got := app.View().Images; len(got) != 0 {
		t.Fatalf("filter prompt still shows %d images", len(got))
	}

	// Compact width hides covers.
	m = send(m, escKey).(shelfModel)
	m = send(m, tea.WindowSizeMsg{Width: 40, Height: 14}).(shelfModel)
	app.width, app.height = 40, 14
	app.shelf = m
	if got := app.View().Images; len(got) != 0 {
		t.Fatalf("compact shelf still shows %d images", len(got))
	}
}

func TestShelfTabSendsSourceSwitchMsg(t *testing.T) {
	isolateHome(t)
	m := newShelfModel(nil, config.DefaultPreferences())
	m.width, m.height = 80, 24
	_, cmd := m.Update(tabKey)
	if cmd == nil {
		t.Fatal("shelf tab returned no command")
	}
	if _, ok := cmd().(sourceSwitchMsg); !ok {
		t.Fatalf("shelf tab message = %T, want sourceSwitchMsg", cmd())
	}

	lib := newLibraryModel(nil, &config.Config{})
	lib.width, lib.height = 80, 24
	_, cmd = lib.Update(tabKey)
	if cmd == nil {
		t.Fatal("library tab returned no command")
	}
	if _, ok := cmd().(sourceSwitchMsg); !ok {
		t.Fatalf("library tab message = %T, want sourceSwitchMsg", cmd())
	}

	login := newLoginModel(nil, &config.Config{})
	login.width, login.height = 80, 24
	_, cmd = login.Update(tabKey)
	if cmd == nil {
		t.Fatal("login tab returned no command")
	}
	if _, ok := cmd().(sourceSwitchMsg); !ok {
		t.Fatalf("login tab message = %T, want sourceSwitchMsg", cmd())
	}

	o := newOPDSModel(nil, config.DefaultPreferences(), t.TempDir())
	o.width, o.height = 80, 24
	_, cmd = o.Update(tabKey)
	if cmd == nil {
		t.Fatal("opds tab returned no command")
	}
	if _, ok := cmd().(sourceSwitchMsg); !ok {
		t.Fatalf("opds tab message = %T, want sourceSwitchMsg", cmd())
	}
}

func TestShelfAddsFolderThroughAppAndPersistsPreferences(t *testing.T) {
	home := isolateHome(t)
	dir1 := t.TempDir()
	writeShelfBook(t, dir1, "Alpha.txt", "Alpha line.\n")
	dir2 := t.TempDir()
	writeShelfBook(t, dir2, "Omega.txt", "Omega line.\n")

	app, err := NewAppWithOptions(StartOptions{LibraryDir: dir1})
	if err != nil {
		t.Fatalf("NewAppWithOptions: %v", err)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	sm := app.shelf.(shelfModel)
	app.Update(sm.loadCmd()())
	assertContains(t, app.render(), "Alpha")
	assertNotContains(t, app.render(), "Omega")

	// a opens the add prompt; S is typed into the path, not settings.
	app.Update(runeKey("a"))
	if !app.shelf.(shelfModel).addMode {
		t.Fatal("a did not open the add-folder prompt")
	}
	app.Update(runeKey("S"))
	if app.screen != screenShelf {
		t.Fatalf("S in the add prompt changed screen to %v", app.screen)
	}
	if got := app.shelf.(shelfModel).addInput.Value(); got != "S" {
		t.Fatalf("add prompt input = %q, want typed S", got)
	}
	app.Update(escKey)
	if app.shelf.(shelfModel).addMode {
		t.Fatal("esc did not cancel the add-folder prompt")
	}
	app.Update(runeKey("a"))
	app.Update(pasteKey(dir2))
	_, cmd := app.Update(enterKey)
	if cmd == nil {
		t.Fatal("add prompt enter returned no command")
	}
	drive(app, cmd)

	prefs, err := config.LoadPreferences()
	if err != nil {
		t.Fatalf("LoadPreferences: %v", err)
	}
	found := false
	for _, d := range prefs.LibraryDirs {
		if d == dir2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("LibraryDirs = %v, want %q saved", prefs.LibraryDirs, dir2)
	}
	assertContains(t, app.render(), "Omega")
	assertFits(t, app.render(), 80, 24)

	if got := expandHome("~/Books/Test"); got != filepath.Join(home, "Books", "Test") {
		t.Fatalf("expandHome = %q", got)
	}
}

func TestShelfSettingsKeyAndApplyPreferences(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeShelfBook(t, dir, "Alpha.txt", "Alpha first line.\n\nAlpha body.")
	writeShelfBook(t, dir, "Beta.txt", "Beta first line.\n\nBeta body.")
	prefs := config.DefaultPreferences()
	if err := prefs.Save(); err != nil {
		t.Fatalf("save prefs: %v", err)
	}
	app, err := NewAppWithOptions(StartOptions{LibraryDir: dir})
	if err != nil {
		t.Fatalf("NewAppWithOptions: %v", err)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	sm := app.shelf.(shelfModel)
	app.Update(sm.loadCmd()())

	// S opens settings from the shelf.
	app.Update(runeKey("S"))
	if app.screen != screenSettings {
		t.Fatalf("screen = %v, want settings", app.screen)
	}
	s := app.settings.(settingsModel)
	s.cursor = settingIndex("CompactLibrary")
	app.settings = s
	app.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	_, cmd := app.Update(runeKey("s"))
	if cmd == nil {
		t.Fatal("settings save returned no command")
	}
	runCmd(app, cmd)
	if app.screen != screenShelf {
		t.Fatalf("screen = %v after settings close, want shelf", app.screen)
	}
	sm = app.shelf.(shelfModel)
	if !sm.compactLib {
		t.Fatal("saved CompactLibrary was not applied to the shelf")
	}
	assertFits(t, app.render(), 80, 24)

	// In filter mode S is typed into the filter and settings stays closed.
	app.Update(runeKey("/"))
	app.Update(runeKey("S"))
	if app.screen != screenShelf {
		t.Fatalf("S in filter mode changed screen to %v", app.screen)
	}
	sm = app.shelf.(shelfModel)
	if !sm.filterMode || sm.filter != "S" {
		t.Fatalf("filter mode=%v filter=%q, want typed S", sm.filterMode, sm.filter)
	}
}

func TestAppStartsOnShelfAndCyclesSources(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeShelfBook(t, dir, "Alpha.txt", "Alpha line.\n")

	app, err := NewAppWithOptions(StartOptions{LibraryDir: dir})
	if err != nil {
		t.Fatalf("NewAppWithOptions: %v", err)
	}
	if app.screen != screenShelf {
		t.Fatalf("startup screen = %v, want shelf", app.screen)
	}
	sm := app.shelf.(shelfModel)
	if len(sm.dirs) != 1 || sm.dirs[0] != dir {
		t.Fatalf("shelf dirs = %v, want [%s]", sm.dirs, dir)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	app.Update(sm.loadCmd()())
	assertContains(t, app.render(), "Alpha")
	assertFits(t, app.render(), 80, 24)

	// Logged out: shelf -> login -> OPDS -> shelf.
	next, cmd := app.Update(tabKey)
	app = next.(*App)
	if cmd == nil {
		t.Fatal("shelf tab returned no command")
	}
	_, _ = app.Update(cmd())
	if app.screen != screenLogin {
		t.Fatalf("screen = %v after shelf tab while logged out, want login", app.screen)
	}
	assertContains(t, app.render(), "[PocketBook Cloud]")
	next, cmd = app.Update(tabKey)
	app = next.(*App)
	if cmd == nil {
		t.Fatal("login tab returned no command")
	}
	_, _ = app.Update(cmd())
	if app.screen != screenOPDS {
		t.Fatalf("screen = %v after login tab, want opds", app.screen)
	}
	next, cmd = app.Update(tabKey)
	app = next.(*App)
	if cmd == nil {
		t.Fatal("opds tab returned no command")
	}
	_, _ = app.Update(cmd())
	if app.screen != screenShelf {
		t.Fatalf("screen = %v after opds tab, want shelf", app.screen)
	}

	// A stored login still starts on the shelf, then cycles shelf -> library ->
	// OPDS -> shelf.
	if err := (&config.Config{Token: "token"}).Save(); err != nil {
		t.Fatalf("save config: %v", err)
	}
	app2, err := NewAppWithOptions(StartOptions{})
	if err != nil {
		t.Fatalf("NewAppWithOptions logged in: %v", err)
	}
	if app2.screen != screenShelf {
		t.Fatalf("logged-in startup screen = %v, want shelf", app2.screen)
	}
	app2.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	next, cmd = app2.Update(tabKey)
	app2 = next.(*App)
	if cmd == nil {
		t.Fatal("shelf tab returned no command")
	}
	_, _ = app2.Update(cmd())
	if app2.screen != screenLibrary || app2.library == nil {
		t.Fatalf("screen = %v library=%v after shelf tab logged in, want library", app2.screen, app2.library)
	}
	next, cmd = app2.Update(tabKey)
	app2 = next.(*App)
	if cmd == nil {
		t.Fatal("library tab returned no command")
	}
	_, _ = app2.Update(cmd())
	if app2.screen != screenOPDS || app2.opds == nil {
		t.Fatalf("screen = %v opds=%v after library tab, want opds", app2.screen, app2.opds)
	}
	next, cmd = app2.Update(tabKey)
	app2 = next.(*App)
	if cmd == nil {
		t.Fatal("opds tab returned no command")
	}
	_, _ = app2.Update(cmd())
	if app2.screen != screenShelf {
		t.Fatalf("screen = %v after opds tab, want shelf", app2.screen)
	}
}

func TestNewAppWithOptionsOpensBookFromPathAndBytes(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	path := writeShelfBook(t, dir, "Direct.txt", "Direct opening text.\n\nSecond paragraph here.")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	wantID := hex.EncodeToString(sum[:])

	app, err := NewAppWithOptions(StartOptions{OpenPath: path})
	if err != nil {
		t.Fatalf("NewAppWithOptions(OpenPath): %v", err)
	}
	if app.screen != screenReader {
		t.Fatalf("screen = %v, want reader", app.screen)
	}
	r, ok := app.reader.(readerModel)
	if !ok || r.content == nil || r.bookHash != wantID {
		t.Fatalf("reader = %+v, want hash %s", r, wantID)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assertContains(t, app.render(), "Direct opening text.")
	assertFits(t, app.render(), 80, 24)

	// stdin bytes open directly too, with their own content hash.
	bytesData := []byte("Stdin text line.\n\nMore stdin.")
	app2, err := NewAppWithOptions(StartOptions{OpenBytes: bytesData, OpenName: "notes.txt"})
	if err != nil {
		t.Fatalf("NewAppWithOptions(OpenBytes): %v", err)
	}
	if app2.screen != screenReader {
		t.Fatalf("screen = %v, want reader", app2.screen)
	}
	sum2 := sha256.Sum256(bytesData)
	r2 := app2.reader.(readerModel)
	if r2.bookHash != hex.EncodeToString(sum2[:]) {
		t.Fatalf("bytes hash = %q", r2.bookHash)
	}
	app2.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assertContains(t, app2.render(), "Stdin text line.")

	// A missing path returns a descriptive error.
	if _, err := NewAppWithOptions(StartOptions{OpenPath: filepath.Join(dir, "missing.txt")}); err == nil || !strings.Contains(err.Error(), "missing.txt") {
		t.Fatalf("missing path error = %v", err)
	}
}

func TestShelfAppOpensBookAndReturnsToShelfWithProgress(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeShelfBook(t, dir, "Alpha.txt", "First line of alpha.\n\nSecond paragraph of alpha.")
	app, err := NewAppWithOptions(StartOptions{LibraryDir: dir})
	if err != nil {
		t.Fatalf("NewAppWithOptions: %v", err)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	sm := app.shelf.(shelfModel)
	app.Update(sm.loadCmd()())

	next, openCmd := app.Update(enterKey)
	app = next.(*App)
	if openCmd == nil {
		t.Fatal("shelf enter returned no command")
	}
	openMsg, ok := openCmd().(OpenBookMsg)
	if !ok || openMsg.Err != nil {
		t.Fatalf("open message = %+v", openMsg)
	}
	next, _ = app.Update(openMsg)
	app = next.(*App)
	if app.screen != screenReader {
		t.Fatalf("screen = %v after opening a local book, want reader", app.screen)
	}
	assertContains(t, app.render(), "First line of alpha.")
	assertFits(t, app.render(), 80, 24)

	app.Update(runeKey("j"))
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
	if app.screen != screenShelf {
		t.Fatalf("screen = %v after leaving the reader, want shelf", app.screen)
	}
	sm = app.shelf.(shelfModel)
	if _, ok := sm.percents[openMsg.BookHash]; !ok {
		t.Fatalf("shelf did not refresh saved progress for %s", openMsg.BookHash)
	}
	assertContains(t, app.render(), "Alpha")
	assertFits(t, app.render(), 80, 24)
}
