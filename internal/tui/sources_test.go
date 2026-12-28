package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aliefe04/colophon/internal/config"
)

func TestSourceTabRowFitsAndMarksTheActivePane(t *testing.T) {
	activeForms := map[sourcePane][]string{
		paneLocal: {"[Local]", "[1 Local]"},
		paneCloud: {"[Cloud]", "[2 Cloud]", "[PocketBook Cloud]", "[2 PocketBook Cloud]"},
		paneOPDS:  {"[OPDS]", "[3 OPDS]"},
	}
	for _, width := range []int{20, 40, 80} {
		for _, active := range []sourcePane{paneLocal, paneCloud, paneOPDS} {
			row := sourceTabRow(width, active, "12 books", true)
			if got := lipgloss.Width(row); got > width {
				t.Fatalf("width %d active %d: row is %d cells wide: %q", width, active, got, row)
			}
			plain := ansi.Strip(row)
			found := false
			for _, form := range activeForms[active] {
				if strings.Contains(plain, form) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("width %d active %d: active tab missing from %q", width, active, plain)
			}
		}
	}
}

func TestSourceKeysSendDirectSelection(t *testing.T) {
	isolateHome(t)
	cases := []struct {
		name  string
		model interface {
			Update(tea.Msg) (tea.Model, tea.Cmd)
		}
		key      string
		wantPane sourcePane
	}{
		{"shelf", shelfModel{width: 80, height: 24}, "3", paneOPDS},
		{"library", libraryModel{width: 80, height: 24, cfg: &config.Config{}}, "1", paneLocal},
		{"opds", opdsModel{width: 80, height: 24}, "2", paneCloud},
	}
	for _, tc := range cases {
		_, cmd := tc.model.Update(runeKey(tc.key))
		if cmd == nil {
			t.Fatalf("%s key %s returned no command", tc.name, tc.key)
		}
		msg, ok := cmd().(sourceSelectMsg)
		if !ok || msg.pane != tc.wantPane {
			t.Fatalf("%s key %s = %#v, want sourceSelectMsg{%v}", tc.name, tc.key, cmd(), tc.wantPane)
		}
	}
}

func TestAppSourceShortcutsSwitchPanes(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	writeShelfBook(t, dir, "Alpha.txt", "Alpha line.\n")
	app, err := NewAppWithOptions(StartOptions{LibraryDir: dir})
	if err != nil {
		t.Fatalf("NewAppWithOptions: %v", err)
	}
	app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	sm := app.shelf.(shelfModel)
	app.Update(sm.loadCmd()())
	view := app.render()
	assertContains(t, view, "[1 Local]")
	assertContains(t, view, "2 PocketBook Cloud")
	assertContains(t, view, "3 OPDS")
	assertFits(t, view, 80, 24)

	// 3 selects OPDS directly, without cycling through the login screen.
	next, cmd := app.Update(runeKey("3"))
	app = next.(*App)
	if cmd == nil {
		t.Fatal("shelf key 3 returned no command")
	}
	_, _ = app.Update(cmd())
	if app.screen != screenOPDS || app.opds == nil {
		t.Fatalf("screen = %v opds=%v after 3, want OPDS", app.screen, app.opds)
	}
	assertContains(t, app.render(), "[3 OPDS]")
	assertFits(t, app.render(), 80, 24)

	// 1 returns to the local shelf and rescans its folders.
	next, cmd = app.Update(runeKey("1"))
	app = next.(*App)
	if cmd == nil {
		t.Fatal("opds key 1 returned no command")
	}
	_, _ = app.Update(cmd())
	if app.screen != screenShelf {
		t.Fatalf("screen = %v after 1, want shelf", app.screen)
	}

	// 2 without a stored session opens the sign-in screen with Cloud active.
	next, cmd = app.Update(runeKey("2"))
	app = next.(*App)
	if cmd == nil {
		t.Fatal("shelf key 2 returned no command")
	}
	_, _ = app.Update(cmd())
	if app.screen != screenLogin {
		t.Fatalf("screen = %v after 2 logged out, want login", app.screen)
	}
	view = app.render()
	assertContains(t, view, "[PocketBook Cloud]")
	assertContains(t, view, "Sign in")
	assertFits(t, view, 80, 24)
}

func TestSourceTabsFitTheSmallestSupportedTerminal(t *testing.T) {
	isolateHome(t)
	for _, size := range []struct{ w, h int }{{20, 8}, {40, 14}, {80, 24}} {
		shelf := newShelfModel(nil, config.DefaultPreferences())
		shelf = send(shelf, tea.WindowSizeMsg{Width: size.w, Height: size.h}).(shelfModel)
		assertFits(t, shelf.render(), size.w, size.h)

		lib := newLibraryModel(nil, &config.Config{})
		lib = send(lib, tea.WindowSizeMsg{Width: size.w, Height: size.h}).(libraryModel)
		assertFits(t, lib.render(), size.w, size.h)

		opds := newOPDSModel(nil, config.DefaultPreferences(), t.TempDir())
		opds = send(opds, tea.WindowSizeMsg{Width: size.w, Height: size.h}).(opdsModel)
		assertFits(t, opds.render(), size.w, size.h)

		login := newLoginModel(nil, &config.Config{})
		login = send(login, tea.WindowSizeMsg{Width: size.w, Height: size.h}).(loginModel)
		assertFits(t, login.render(), size.w, size.h)
	}
}

func TestOPDSReaderLeaveReturnsToCatalog(t *testing.T) {
	isolateHome(t)
	app := &App{
		screen:       screenReader,
		readerOrigin: screenOPDS,
		opds:         newOPDSModel(nil, config.DefaultPreferences(), t.TempDir()),
	}
	next, _ := app.Update(readerLeftMsg{bookHash: "x"})
	app = next.(*App)
	if app.screen != screenOPDS {
		t.Fatalf("screen = %v after leaving an OPDS book, want OPDS", app.screen)
	}
}
