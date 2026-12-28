package tui

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	pbc "github.com/micronull/pocketbook-cloud-client"

	"github.com/aliefe04/colophon/internal/api"
	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/library"
	"github.com/aliefe04/colophon/internal/opds"
	"github.com/aliefe04/colophon/internal/reader"
)

type screen int

const (
	screenLogin screen = iota
	screenLibrary
	screenDetail
	screenReader
	screenResume
	screenSettings
	screenShelf
	screenOPDS
)

// StartOptions selects the first screen. OpenPath or OpenBytes opens a book
// directly in the reader; LibraryDir shows one folder in the shelf instead of
// the configured library folders.
type StartOptions struct {
	OpenPath   string
	OpenBytes  []byte
	OpenName   string
	LibraryDir string
}

type App struct {
	screen         screen
	login          tea.Model
	library        tea.Model
	detail         tea.Model
	reader         tea.Model
	resume         tea.Model
	settings       tea.Model
	shelf          tea.Model
	opds           tea.Model
	settingsOrigin screen
	readerOrigin   screen
	libraryDir     string
	prefs          config.Preferences
	prefsErr       error
	client         *api.Client
	cfg            *config.Config
	renewTried     bool
	width          int
	height         int
	protocol       tea.ImageProtocol
	cellW, cellH   int
}

func NewApp() (*App, error) {
	return NewAppWithOptions(StartOptions{})
}

func NewAppWithOptions(opts StartOptions) (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	// lipgloss otherwise queries the terminal background lazily, in the middle
	// of rendering. Asking now, before Bubble Tea takes over the terminal,
	// keeps the adaptive colors deterministic.
	terminalDarkBackground = lipgloss.HasDarkBackground(os.Stdin, os.Stdout)

	client := api.New()

	app := &App{
		client:     client,
		cfg:        cfg,
		libraryDir: opts.LibraryDir,
	}
	app.prefs, app.prefsErr = config.LoadPreferences()
	applyTheme(app.prefs)

	if opts.OpenPath != "" || opts.OpenBytes != nil {
		msg, err := startOpenBook(opts)
		if err != nil {
			return nil, err
		}
		r := newReaderSession(msg, nil, 0, 0)
		r.applyPreferences(app.preferences())
		r.setBookContext(msg.BookAuthor, msg.BookPath)
		app.screen = screenReader
		app.reader = r
		app.readerOrigin = screenShelf
	} else {
		app.screen = screenShelf
		app.shelf = app.sized(newShelfModel(app.shelfDirs(), app.preferences()))
	}
	app.applyPreferences(app.preferences())
	resetOriginalExports()

	return app, nil
}

// Run starts the terminal program with the given start options.
func Run(opts StartOptions) error {
	app, err := NewAppWithOptions(opts)
	if err != nil {
		return err
	}
	defer app.Close()
	p := tea.NewProgram(app, app.ProgramOptions()...)
	_, err = p.Run()
	return err
}

func (a *App) Init() tea.Cmd {
	var cmd tea.Cmd
	switch a.screen {
	case screenLogin:
		cmd = a.login.Init()
	case screenLibrary:
		cmd = a.library.Init()
	case screenDetail:
		cmd = a.detail.Init()
	case screenShelf:
		cmd = a.shelf.Init()
	case screenOPDS:
		cmd = a.opds.Init()
	case screenReader:
		if a.reader != nil {
			cmd = a.reader.Init()
		}
	}
	support := requestImageSupportCmd()
	if cmd == nil {
		cmd = support
	} else {
		cmd = tea.Batch(cmd, support)
	}
	if a.cfg.NeedsRenewal(time.Now()) {
		// Renew in the background, so the app never waits for a rejected
		// request before keeping the session alive.
		a.renewTried = true
		cmd = tea.Batch(cmd, a.renewSession())
	}
	return cmd
}

func requestImageSupportCmd() tea.Cmd {
	return func() tea.Msg { return tea.RequestImageSupport() }
}

func (a *App) ProgramOptions() []tea.ProgramOption {
	if a.prefs.ImageBackend == "blocks" {
		return []tea.ProgramOption{tea.WithImageProtocol(tea.ImageProtocolHalfBlocks)}
	}
	return nil
}

func (a *App) Close() error {
	cleanupTempFiles()
	if r, ok := a.reader.(readerModel); ok {
		r.finishSession()
		a.reader = r
	}
	return nil
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "S" && (a.screen == screenReader || a.screen == screenLibrary || a.screen == screenDetail || a.screen == screenShelf || a.screen == screenOPDS) {
			if library, ok := a.library.(libraryModel); ok && a.screen == screenLibrary && library.filterMode {
				return a, a.dispatch(msg)
			}
			if shelf, ok := a.shelf.(shelfModel); ok && a.screen == screenShelf && (shelf.filterMode || shelf.addMode) {
				return a, a.dispatch(msg)
			}
			if o, ok := a.opds.(opdsModel); ok && a.screen == screenOPDS && o.addMode {
				return a, a.dispatch(msg)
			}
			if r, ok := a.reader.(readerModel); ok && a.screen == screenReader && r.phase == phaseSyncing {
				return a, nil
			}
			a.settingsOrigin = a.screen
			a.settings = a.sized(settingsModel{draft: a.preferences(), err: a.prefsErr})
			a.screen = screenSettings
			return a, nil
		}
	case sourceSwitchMsg:
		return a.switchSource()
	case sourceSelectMsg:
		return a.showSource(msg.pane)
	case shelfAddDirRequest:
		prefs := a.preferences()
		dir := strings.TrimSpace(msg.dir)
		if dir == "" {
			return a, nil
		}
		dir = filepath.Clean(dir)
		found := false
		for _, d := range prefs.LibraryDirs {
			if d == dir {
				found = true
				break
			}
		}
		if !found {
			prefs.LibraryDirs = append(append([]string(nil), prefs.LibraryDirs...), dir)
		}
		saveErr := prefs.Save()
		if saveErr == nil {
			a.prefs = prefs
			a.prefsErr = nil
		}
		return a, update(&a.shelf, shelfAddedMsg{dir: dir, saveErr: saveErr})
	case settingsClosedMsg:
		a.screen = a.settingsOrigin
		if msg.saved {
			a.prefsErr = nil
			a.applyPreferences(msg.prefs)
		}
		return a, nil
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		return a, a.broadcast(msg)

	case tea.ImageSupportMsg:
		cw, ch := cellSize(msg.CellWidth, msg.CellHeight)
		a.protocol = msg.Protocol
		a.cellW, a.cellH = cw, ch
		return a, update(&a.reader, tea.ImageSupportMsg{Protocol: msg.Protocol, CellWidth: cw, CellHeight: ch})

	case LoginSuccessMsg:
		a.screen = screenLibrary
		a.library = a.sized(newLibraryModel(a.client, a.cfg))
		a.applyPreferences(a.preferences())
		return a, a.library.Init()

	case ShowDetailMsg:
		a.screen = screenDetail
		a.detail = a.sized(newDetailModel(msg.Book, a.client, a.cfg))
		return a, a.detail.Init()

	case BackToLibraryMsg:
		a.screen = screenLibrary
		// Falls through to the dispatch below, so the library can clear the
		// status it showed for the book it opened.

	case OpenBookMsg:
		if msg.Err == nil {
			return a.openReader(msg)
		}
		if isUnauthorized(msg.Err) {
			if !a.renewTried {
				a.renewTried = true
				if cmd := a.renewSession(); cmd != nil {
					return a, cmd
				}
			}
			return a, a.reauthenticate()
		}
		return a, a.deliverOpenError(msg)

	case UnauthorizedMsg:
		if !a.renewTried {
			a.renewTried = true
			if cmd := a.renewSession(); cmd != nil {
				return a, cmd
			}
		}
		return a, a.reauthenticate()

	case sessionRenewedMsg:
		// A background renewal keeps the stored session alive for months.
		if msg.err != nil {
			if isAuthFailure(msg.err) {
				return a, a.reauthenticate()
			}
			return a, nil
		}
		a.cfg.SetSession(msg.token.AccessToken, msg.token.RefreshToken, msg.token.ExpiresIn)
		if a.cfg.Save() != nil {
			// The session in memory is valid, so reading continues. The next
			// successful write stores the new tokens.
			return a, nil
		}
		return a, nil

	case readerLeftMsg:
		// A book opened from OPDS returns to the catalog, so browsing carries
		// on where it left off. A book opened from the shelf returns to the
		// shelf, which refreshes saved progress.
		if a.readerOrigin == screenOPDS && a.opds != nil {
			a.screen = screenOPDS
			return a, update(&a.opds, msg)
		}
		if a.readerOrigin == screenShelf || a.readerOrigin == screenOPDS {
			a.screen = screenShelf
			var cmd tea.Cmd
			if _, ok := a.shelf.(shelfModel); !ok {
				cmd = a.ensureShelf()
			}
			cmd = tea.Batch(cmd, update(&a.shelf, msg))
			if a.opds != nil {
				cmd = tea.Batch(cmd, update(&a.opds, msg))
			}
			return a, cmd
		}
		// The library shows the notice, and a confirmed Cloud state updates the
		// book in the list.
		a.screen = screenLibrary
		return a, update(&a.library, msg)

	case booksLoadedMsg:
		// The library loads in the background, so its result must reach it even
		// when another screen is showing. A good load proves the session works,
		// so one renewal attempt is allowed again later.
		if msg.err == nil {
			a.renewTried = false
		}
		return a, update(&a.library, msg)

	case downloadProgressMsg:
		// Downloads can start from the library or the detail screen; the result
		// goes to both so each shows it when it is visible again.
		return a, tea.Batch(update(&a.library, msg), update(&a.detail, msg))

	case resumeDecisionMsg:
		if msg.cancelled {
			return a.cancelOpen(msg.open.Origin)
		}
		return a.enterReader(msg.open, &msg.chosen)

	case openOriginalResultMsg:
		if a.screen == screenReader || (a.screen == screenSettings && a.settingsOrigin == screenReader) {
			return a, update(&a.reader, msg)
		}
		return a, nil
	case refreshMsg:
		// The background Cloud read belongs to the reader, which may no longer be
		// showing. The reader's session check decides whether the result applies.
		return a, update(&a.reader, msg)
	case dictMsg, kosyncSetupMsg, kosyncFetchMsg, kosyncPutMsg:
		// Background results for the reader are kept until it is shown again.
		return a, update(&a.reader, msg)
	}

	return a, a.dispatch(msg)
}

// dispatch forwards msg to the active screen.
func (a *App) dispatch(msg tea.Msg) tea.Cmd {
	switch a.screen {
	case screenLogin:
		return update(&a.login, msg)
	case screenLibrary:
		return update(&a.library, msg)
	case screenDetail:
		return update(&a.detail, msg)
	case screenReader:
		return update(&a.reader, msg)
	case screenResume:
		return update(&a.resume, msg)
	case screenSettings:
		return update(&a.settings, msg)
	case screenShelf:
		return update(&a.shelf, msg)
	case screenOPDS:
		return update(&a.opds, msg)
	}
	return nil
}

// broadcast forwards msg to every screen that exists, so each one knows the
// terminal size even when it is not showing.
func (a *App) broadcast(msg tea.Msg) tea.Cmd {
	return tea.Batch(
		update(&a.login, msg),
		update(&a.library, msg),
		update(&a.detail, msg),
		update(&a.reader, msg),
		update(&a.resume, msg),
		update(&a.settings, msg),
		update(&a.shelf, msg),
		update(&a.opds, msg),
	)
}

// sized gives a newly created screen the current terminal size, so it lays out
// correctly right away instead of waiting for the next resize event.
func (a *App) sized(m tea.Model) tea.Model {
	if a.width == 0 && a.height == 0 {
		return m
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: a.width, Height: a.height})
	return updated
}

// openReader decides where a book that opened successfully starts. When the
// local save and the Cloud bookmark are on different lines, the user chooses,
// with Cloud selected first. When they share a line, an exact Cloud bookmark is
// used, so its native pointer is kept and nothing is rewritten on close.
// Otherwise the local save is used, or the Cloud bookmark when there is none.
func (a *App) openReader(msg OpenBookMsg) (tea.Model, tea.Cmd) {
	local := localResumePoint(msg.Position, msg.Content, msg.PositionSavedAt)
	if local != nil && msg.Cloud != nil && !local.sameSpot(*msg.Cloud) {
		return a.showResumeChoice(msg, *local, *msg.Cloud)
	}
	if msg.Cloud != nil && !msg.Cloud.approx {
		return a.enterReader(msg, msg.Cloud)
	}
	if local != nil {
		return a.enterReader(msg, local)
	}
	return a.enterReader(msg, msg.Cloud)
}

// showResumeChoice shows the source choice. The screen that started the open
// stays the origin, so a cancel returns there.
func (a *App) showResumeChoice(msg OpenBookMsg, local, cloud resumePoint) (tea.Model, tea.Cmd) {
	a.screen = screenResume
	a.resume = a.sized(newResumeModel(msg, local, cloud))
	return a, nil
}

// newReaderSession builds the reader for a book that opened, at chosen, or at
// the beginning when chosen is nil. It shows any notice about how the book was
// started. Cloud is not read here; showReader starts that check.
func newReaderSession(msg OpenBookMsg, chosen *resumePoint, width, height int) readerModel {
	var pos *reader.Position
	if chosen != nil {
		pos = chosen.position(msg.BookHash)
	}
	r := newReaderModel(msg.Content, msg.BookHash, msg.BookTitle, pos, width, height)
	r.setBookContext(msg.BookAuthor, msg.BookPath)
	if !msg.PositionSavedAt.IsZero() {
		r.localSavedAt = msg.PositionSavedAt
	} else if at, ok := reader.SavedAt(msg.BookHash); ok {
		r.localSavedAt = at
	}
	if chosen != nil && chosen.isImage {
		r.locateImage(chosen.chapter, chosen.imageIndex)
	}
	if chosen != nil && chosen.source == sourceCloud && !chosen.isImage {
		r.withinLinePart = 0
	}
	r.attach(msg.Sync, chosen)
	if text, isErr := resumeNotice(msg, chosen); text != "" {
		r.setStatus(text, isErr)
	}
	return r
}

// enterReader opens the reader at chosen, or at the beginning when chosen is nil.
func (a *App) enterReader(msg OpenBookMsg, chosen *resumePoint) (tea.Model, tea.Cmd) {
	return a.showReader(newReaderSession(msg, chosen, a.width, a.height))
}

// showReader makes r the open reader and starts its background Cloud check. The
// reader it replaces ends its requests first, so their results are ignored and
// their reads are cancelled.
func (a *App) showReader(r readerModel) (tea.Model, tea.Cmd) {
	if old, ok := a.reader.(readerModel); ok {
		old.invalidate()
	}
	if a.screen != screenReader && a.screen != screenSettings {
		a.readerOrigin = a.screen
	}
	r.setImageSupport(a.protocol, a.cellW, a.cellH)
	r.applyPreferences(a.preferences())
	var cmd tea.Cmd
	if r.prefs.CloudAutoRefresh {
		r, cmd = r.startRefresh()
	}
	if setup := r.setupKosync(); setup != nil {
		cmd = batchCmd(setup, cmd)
	}
	a.screen = screenReader
	a.reader = r
	return a, cmd
}

// cancelOpen returns to the screen that started an open. Nothing is read or
// saved.
func (a *App) cancelOpen(origin screen) (tea.Model, tea.Cmd) {
	if origin == screenShelf || origin == screenOPDS {
		a.screen = screenShelf
		return a, tea.Batch(update(&a.shelf, openCancelledMsg{}), update(&a.opds, openCancelledMsg{}))
	}
	if origin == screenDetail {
		a.screen = screenDetail
	} else {
		a.screen = screenLibrary
	}
	return a, tea.Batch(update(&a.library, openCancelledMsg{}), update(&a.detail, openCancelledMsg{}))
}

// deliverOpenError shows a failed open on the screen that started it. The
// current screen does not change. A details screen that now shows another
// book does not take the error.
func (a *App) deliverOpenError(msg OpenBookMsg) tea.Cmd {
	switch msg.Origin {
	case screenLibrary:
		return update(&a.library, msg)
	case screenDetail:
		if d, ok := a.detail.(detailModel); ok && d.book.FastHash == msg.BookHash {
			return update(&a.detail, msg)
		}
	case screenShelf:
		if a.shelf != nil {
			return update(&a.shelf, msg)
		}
	case screenOPDS:
		if a.opds != nil {
			return update(&a.opds, msg)
		}
	}
	return nil
}

// sessionRenewedMsg reports the result of a background session renewal.
type sessionRenewedMsg struct {
	token pbc.Token
	err   error
}

// renewSession trades the stored refresh token for a new access token, so a
// signed-in terminal does not ask for the password again. It returns nil when
// the stored session cannot be renewed.
func (a *App) renewSession() tea.Cmd {
	client, access, refresh := a.client, a.cfg.Token, a.cfg.RefreshToken
	if access == "" || refresh == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		token, err := client.RenewToken(ctx, access, refresh)
		return sessionRenewedMsg{token: token, err: err}
	}
}

// isAuthFailure reports whether err means the account must sign in again. A
// network failure is not an auth failure, so an offline terminal keeps its
// stored session.
func isAuthFailure(err error) bool {
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.Status == http.StatusUnauthorized || httpErr.Status == http.StatusForbidden
	}
	return isUnauthorized(err)
}

// reauthenticate clears the stored session and shows the login screen.
func (a *App) reauthenticate() tea.Cmd {
	a.renewTried = true
	a.cfg.ClearAuth()
	a.cfg.Save()
	a.screen = screenLogin
	a.login = a.sized(newLoginModel(a.client, a.cfg))
	return a.login.Init()
}

// update forwards msg to one screen model and stores the updated model.
func update(model *tea.Model, msg tea.Msg) tea.Cmd {
	if *model == nil {
		return nil
	}
	var cmd tea.Cmd
	*model, cmd = (*model).Update(msg)
	return cmd
}

// renderScreen returns the rendered text of a screen model.
func renderScreen(m tea.Model) string {
	if r, ok := m.(interface{ render() string }); ok {
		return r.render()
	}
	return ""
}

func (a *App) View() tea.View {
	view := tea.NewView(a.render())
	view.AltScreen = true
	if a.preferences().Mouse {
		view.MouseMode = tea.MouseModeCellMotion
	} else {
		view.MouseMode = tea.MouseModeNone
	}
	view.WindowTitle = "colophon"
	switch a.screen {
	case screenReader:
		if r, ok := a.reader.(interface{ viewImages() []tea.Image }); ok {
			view.Images = r.viewImages()
		}
		if r, ok := a.reader.(readerModel); ok && r.content != nil && len(r.content.Chapters) > 0 {
			view.WindowTitle = r.windowTitle()
		}
	case screenShelf:
		if s, ok := a.shelf.(interface{ viewImages() []tea.Image }); ok {
			view.Images = s.viewImages()
		}
	}
	return view
}

// sourceSwitchMsg asks the app to show the next source. The shelf cycles to
// PocketBook Cloud, the library to OPDS, and OPDS back to the shelf.
type sourceSwitchMsg struct{}

// switchSource cycles the tabs: Local -> Cloud (or sign-in) -> OPDS -> Local.
func (a *App) switchSource() (tea.Model, tea.Cmd) {
	switch a.screen {
	case screenShelf:
		return a.showSource(paneCloud)
	case screenLogin:
		return a.showSource(paneOPDS)
	case screenLibrary:
		return a.showSource(paneOPDS)
	case screenOPDS:
		return a.showSource(paneLocal)
	}
	return a, nil
}

// showSource shows one source pane directly. Selecting the pane already shown
// does nothing. Cloud shows the login screen when no stored session exists.
func (a *App) showSource(target sourcePane) (tea.Model, tea.Cmd) {
	switch target {
	case paneLocal:
		if a.screen == screenShelf {
			return a, nil
		}
		a.screen = screenShelf
		if _, ok := a.shelf.(shelfModel); !ok {
			return a, a.ensureShelf()
		}
		if s, ok := a.shelf.(shelfModel); ok {
			// Rescan on return: an OPDS download lands in a library folder.
			s.loading = true
			s.err = nil
			s.setStatus("", false)
			a.shelf = s
			return a, s.loadCmd()
		}
		return a, nil
	case paneCloud:
		if a.cfg != nil && a.cfg.IsLoggedIn() {
			if a.screen == screenLibrary {
				return a, nil
			}
			if a.library == nil {
				a.library = a.sized(newLibraryModel(a.client, a.cfg))
			}
			a.screen = screenLibrary
			return a, a.library.Init()
		}
		if a.screen == screenLogin {
			return a, nil
		}
		if a.login == nil {
			a.login = a.sized(newLoginModel(a.client, a.cfg))
		}
		a.screen = screenLogin
		return a, a.login.Init()
	case paneOPDS:
		if a.screen == screenOPDS {
			return a, nil
		}
		if a.opds == nil {
			a.opds = a.sized(newOPDSModel(opds.NewClient(2*time.Minute), a.preferences(), a.opdsDownloadDir()))
		}
		a.screen = screenOPDS
		return a, a.opds.Init()
	}
	return a, nil
}

// shelfDirs returns the folders the shelf scans: the launch override, the
// configured library folders, or the default folders.
func (a *App) shelfDirs() []string {
	if a.libraryDir != "" {
		return []string{a.libraryDir}
	}
	prefs := a.preferences()
	if len(prefs.LibraryDirs) > 0 {
		return append([]string(nil), prefs.LibraryDirs...)
	}
	return library.DefaultDirs()
}

// ensureShelf creates the shelf model when it does not exist yet and starts
// its scan. It returns nil when the shelf already exists.
func (a *App) ensureShelf() tea.Cmd {
	if _, ok := a.shelf.(shelfModel); ok {
		return nil
	}
	a.shelf = a.sized(newShelfModel(a.shelfDirs(), a.preferences()))
	return a.shelf.Init()
}

// opdsDownloadDir is the first folder of the shelf configuration.
func (a *App) opdsDownloadDir() string {
	if a.libraryDir != "" {
		return a.libraryDir
	}
	prefs := a.preferences()
	if len(prefs.LibraryDirs) > 0 {
		return prefs.LibraryDirs[0]
	}
	if dirs := library.DefaultDirs(); len(dirs) > 0 {
		return dirs[0]
	}
	return "."
}

func (a *App) render() string {
	var view string
	switch a.screen {
	case screenLogin:
		view = renderScreen(a.login)
	case screenLibrary:
		view = renderScreen(a.library)
	case screenDetail:
		view = renderScreen(a.detail)
	case screenReader:
		view = renderScreen(a.reader)
	case screenResume:
		view = renderScreen(a.resume)
	case screenSettings:
		view = renderScreen(a.settings)
	case screenShelf:
		view = renderScreen(a.shelf)
	case screenOPDS:
		view = renderScreen(a.opds)
	}
	if a.prefsErr != nil && a.screen != screenSettings {
		rows := strings.Split(view, "\n")
		if len(rows) > 0 {
			w, _ := termSize(a.width, a.height)
			rows[0] = errorStyle.Render(truncate("Preferences error. S:settings", w))
			view = strings.Join(rows, "\n")
		}
	}
	if theme := a.preferences().Theme; theme != "auto" && theme != "terminal" {
		view = lipgloss.NewStyle().Background(colorBackground).Render(view)
	}
	return view
}
