package tui

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/library"
	"github.com/aliefe04/colophon/internal/opds"
)

const (
	// opdsRowHeight is the number of rows one catalog or entry takes.
	opdsRowHeight = 2
	// opdsChromeRows is the tab row, the feed title row, and the blank, status
	// and hint rows.
	opdsChromeRows = 5
	// opdsMaxDownloadBytes bounds one acquisition download (300 MiB).
	opdsMaxDownloadBytes = 300 << 20
)

type opdsFrame struct {
	url            string
	title          string
	feed           *opds.Feed
	cursor, scroll int
}

type opdsModel struct {
	client         *opds.Client
	prefs          config.Preferences
	downloadDir    string
	catalogs       []config.Catalog
	stack          []opdsFrame
	cursor, scroll int
	catalogCursor  int
	catalogScroll  int
	loading        bool
	err            error
	statusMsg      string
	statusIsError  bool
	width, height  int
	loadID         int
	addMode        bool
	addInput       textinput.Model
}

func newOPDSModel(client *opds.Client, prefs config.Preferences, downloadDir string) opdsModel {
	if downloadDir == "" {
		if len(prefs.LibraryDirs) > 0 {
			downloadDir = prefs.LibraryDirs[0]
		} else if dirs := library.DefaultDirs(); len(dirs) > 0 {
			downloadDir = dirs[0]
		} else {
			downloadDir = "."
		}
	}
	if client == nil {
		client = opds.NewClient(2 * time.Minute)
	}
	m := opdsModel{
		client:      client,
		prefs:       prefs,
		downloadDir: downloadDir,
	}
	m.catalogs, m.err = config.LoadCatalogs()
	if m.err != nil {
		m.setStatus(fmt.Sprintf("Catalog list failed: %v", m.err), true)
	}
	m.addInput = textinput.New()
	m.addInput.Placeholder = "https://example.com/opds"
	styles := m.addInput.Styles()
	styles.Focused.Prompt = accentStyle
	styles.Blurred.Prompt = accentStyle
	m.addInput.SetStyles(styles)
	m.addInput.SetWidth(40)
	return m
}

func (m opdsModel) Init() tea.Cmd { return nil }

type opdsFeedLoadedMsg struct {
	id   int
	url  string
	feed *opds.Feed
	err  error
}

func (m opdsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		w, _ := termSize(m.width, m.height)
		m.addInput.SetWidth(min(max(w-8, 10), 50))
		m.adjustScroll()
		return m, nil

	case tea.KeyPressMsg:
		if m.addMode {
			return m.handleAddKey(msg)
		}
		return m.handleKey(msg)

	case tea.PasteMsg:
		if m.addMode {
			var cmd tea.Cmd
			m.addInput, cmd = m.addInput.Update(msg)
			return m, cmd
		}
		return m, nil

	case opdsFeedLoadedMsg:
		if msg.id != m.loadID {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			m.setStatus(fmt.Sprintf("Load failed: %v", msg.err), true)
			return m, nil
		}
		if len(m.stack) == 0 || m.stack[len(m.stack)-1].url != msg.url {
			return m, nil
		}
		m.err = nil
		frame := &m.stack[len(m.stack)-1]
		frame.feed = msg.feed
		if frame.feed != nil && frame.feed.Title != "" {
			frame.title = frame.feed.Title
		}
		m.setStatus("", false)
		m.cursor = min(m.cursor, max(m.listLen()-1, 0))
		m.adjustScroll()
		return m, nil

	case OpenBookMsg:
		if msg.Err != nil {
			m.setStatus(fmt.Sprintf("Open failed: %v", msg.Err), true)
		}
		return m, nil

	case readerLeftMsg:
		if !m.statusIsError && strings.HasPrefix(m.statusMsg, "Downloading") {
			m.setStatus("", false)
		}
		return m, nil
	}
	return m, nil
}

func (m *opdsModel) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsError = isErr
}

func (m opdsModel) listLen() int {
	if len(m.stack) == 0 {
		return len(m.catalogs)
	}
	feed := m.stack[len(m.stack)-1].feed
	if feed == nil {
		return 0
	}
	return len(feed.Entries)
}

func (m opdsModel) listCapacity() int {
	_, h := termSize(m.width, m.height)
	return max((h-opdsChromeRows)/opdsRowHeight, 1)
}

func (m *opdsModel) adjustScroll() {
	m.scroll = scrollWindow(m.scroll, m.cursor, m.listLen(), m.listCapacity())
}

func (m *opdsModel) cursorDown() {
	if m.cursor < m.listLen()-1 {
		m.cursor++
	}
	m.adjustScroll()
}

func (m *opdsModel) cursorUp() {
	if m.cursor > 0 {
		m.cursor--
	}
	m.adjustScroll()
}

func (m opdsModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "tab":
		return m, func() tea.Msg { return sourceSwitchMsg{} }

	case "1":
		return m, func() tea.Msg { return sourceSelectMsg{pane: paneLocal} }

	case "2":
		return m, func() tea.Msg { return sourceSelectMsg{pane: paneCloud} }

	case "3":
		return m, func() tea.Msg { return sourceSelectMsg{pane: paneOPDS} }

	case "j", "down":
		m.cursorDown()

	case "k", "up":
		m.cursorUp()

	case "g":
		m.cursor = 0
		m.adjustScroll()

	case "G":
		m.cursor = max(m.listLen()-1, 0)
		m.adjustScroll()

	case "pgup":
		m.cursor = max(m.cursor-m.listCapacity(), 0)
		m.adjustScroll()

	case "pgdown":
		m.cursor = min(m.cursor+m.listCapacity(), max(m.listLen()-1, 0))
		m.adjustScroll()

	case "enter":
		return m.handleEnter()

	case "backspace", "esc", "b":
		return m.goBack()

	case "r":
		return m.reload()

	case "a":
		m.addMode = true
		m.addInput.SetValue("")
		m.addInput.Focus()
		m.setStatus("", false)
		return m, textinput.Blink

	case "x":
		if len(m.stack) == 0 {
			return m.removeSelectedCatalog()
		}
	}
	return m, nil
}

func (m opdsModel) handleEnter() (tea.Model, tea.Cmd) {
	if len(m.stack) == 0 {
		if m.cursor < 0 || m.cursor >= len(m.catalogs) {
			return m, nil
		}
		catalog := m.catalogs[m.cursor]
		m.catalogCursor, m.catalogScroll = m.cursor, m.scroll
		m.cursor, m.scroll = 0, 0
		m.stack = append(m.stack, opdsFrame{url: catalog.URL, title: catalog.Name})
		return m.beginFetch(catalog.URL)
	}
	top := &m.stack[len(m.stack)-1]
	if top.feed == nil || m.cursor < 0 || m.cursor >= len(top.feed.Entries) {
		return m, nil
	}
	entry := top.feed.Entries[m.cursor]
	if link, ok := entry.DownloadLink(); ok {
		m.setStatus("Downloading…", false)
		return m, opdsDownloadCmd(m.client, m.downloadDir, link)
	}
	if link, ok := entry.SubfeedLink(); ok {
		top.cursor, top.scroll = m.cursor, m.scroll
		m.cursor, m.scroll = 0, 0
		m.stack = append(m.stack, opdsFrame{url: link.Href, title: displayTitle(entry.Title)})
		return m.beginFetch(link.Href)
	}
	m.setStatus("This entry has no download or subfeed link.", false)
	return m, nil
}

func (m opdsModel) beginFetch(target string) (tea.Model, tea.Cmd) {
	m.loading = true
	m.err = nil
	m.loadID++
	id := m.loadID
	m.setStatus("", false)
	client := m.client
	return m, func() tea.Msg {
		feed, err := client.Fetch(context.Background(), target)
		return opdsFeedLoadedMsg{id: id, url: target, feed: feed, err: err}
	}
}

func (m opdsModel) goBack() (tea.Model, tea.Cmd) {
	if len(m.stack) == 0 {
		return m, nil
	}
	m.stack = m.stack[:len(m.stack)-1]
	m.loading = false
	m.err = nil
	m.loadID++
	if !m.statusIsError && strings.HasPrefix(m.statusMsg, "Downloading") {
		m.setStatus("", false)
	}
	if len(m.stack) == 0 {
		m.cursor, m.scroll = m.catalogCursor, m.catalogScroll
	} else {
		top := m.stack[len(m.stack)-1]
		m.cursor, m.scroll = top.cursor, top.scroll
	}
	m.cursor = min(m.cursor, max(m.listLen()-1, 0))
	m.adjustScroll()
	return m, nil
}

func (m opdsModel) reload() (tea.Model, tea.Cmd) {
	if len(m.stack) == 0 {
		m.reloadCatalogs()
		if m.err == nil {
			m.setStatus("", false)
		}
		m.cursor = min(m.cursor, max(len(m.catalogs)-1, 0))
		m.adjustScroll()
		return m, nil
	}
	top := &m.stack[len(m.stack)-1]
	top.feed = nil
	m.cursor, m.scroll = 0, 0
	return m.beginFetch(top.url)
}

func (m *opdsModel) reloadCatalogs() {
	catalogs, err := config.LoadCatalogs()
	m.catalogs = catalogs
	m.err = err
	if err != nil {
		m.setStatus(fmt.Sprintf("Catalog list failed: %v", err), true)
	}
}

func (m opdsModel) handleAddKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.addMode = false
		m.addInput.Blur()
		m.setStatus("", false)
		return m, nil
	case "enter":
		raw := strings.TrimSpace(m.addInput.Value())
		if raw == "" {
			m.addMode = false
			m.addInput.Blur()
			return m, nil
		}
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			m.setStatus("Enter a valid http(s) catalog URL.", true)
			return m, nil
		}
		catalog := config.Catalog{Name: u.Host, URL: raw}
		if err := config.ValidateCatalog(catalog); err != nil {
			m.setStatus(err.Error(), true)
			return m, nil
		}
		next := make([]config.Catalog, 0, len(m.catalogs)+1)
		next = append(next, m.catalogs...)
		next = append(next, catalog)
		if err := config.SaveCatalogs(next); err != nil {
			m.setStatus(fmt.Sprintf("Save failed: %v", err), true)
			return m, nil
		}
		m.addMode = false
		m.addInput.Blur()
		m.stack = nil
		m.reloadCatalogs()
		m.cursor = max(len(m.catalogs)-1, 0)
		m.scroll = 0
		m.adjustScroll()
		if m.err == nil {
			m.setStatus("Added catalog: "+catalog.Name, false)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.addInput, cmd = m.addInput.Update(msg)
	return m, cmd
}

func (m opdsModel) removeSelectedCatalog() (tea.Model, tea.Cmd) {
	if m.cursor < 0 || m.cursor >= len(m.catalogs) {
		return m, nil
	}
	removed := m.catalogs[m.cursor]
	next := make([]config.Catalog, 0, len(m.catalogs)-1)
	next = append(next, m.catalogs[:m.cursor]...)
	next = append(next, m.catalogs[m.cursor+1:]...)
	if err := config.SaveCatalogs(next); err != nil {
		m.setStatus(fmt.Sprintf("Remove failed: %v", err), true)
		return m, nil
	}
	m.catalogs = next
	m.cursor = min(m.cursor, max(len(m.catalogs)-1, 0))
	m.adjustScroll()
	m.setStatus("Removed catalog: "+removed.Name, false)
	return m, nil
}

// opdsDownloadCmd downloads one acquisition link and opens the saved file.
func opdsDownloadCmd(client *opds.Client, dir string, link opds.Link) tea.Cmd {
	return func() tea.Msg {
		path, err := client.Download(context.Background(), link, dir, opdsMaxDownloadBytes)
		if err != nil {
			return OpenBookMsg{Err: fmt.Errorf("download: %w", err), Origin: screenOPDS}
		}
		return openLocalBookMsg(path, screenOPDS)
	}
}

func (m opdsModel) View() tea.View { return tea.NewView(m.render()) }

func (m opdsModel) render() string {
	if tooSmall(m.width, m.height) {
		return tooSmallView(m.width, m.height)
	}
	w, h := termSize(m.width, m.height)
	header := []string{
		sourceTabRow(w, paneOPDS, m.countLabel(), true),
		boldStyle.Render(truncate(m.headerTitle(), w)),
	}
	footer := []string{
		"",
		statusRow(w, m.statusMsg, m.statusIsError),
		m.hintRow(w),
	}
	return frame(w, h, header, m.bodyRows(w), footer)
}

func (m opdsModel) headerTitle() string {
	if len(m.stack) == 0 {
		return "OPDS Catalogs"
	}
	top := m.stack[len(m.stack)-1]
	if top.feed != nil && top.feed.Title != "" {
		return "OPDS · " + top.feed.Title
	}
	if top.title != "" {
		return "OPDS · " + top.title
	}
	return "OPDS Catalog"
}

func (m opdsModel) countLabel() string {
	if len(m.stack) == 0 {
		if len(m.catalogs) == 0 {
			return ""
		}
		if len(m.catalogs) == 1 {
			return "1 catalog"
		}
		return fmt.Sprintf("%d catalogs", len(m.catalogs))
	}
	feed := m.stack[len(m.stack)-1].feed
	if feed == nil {
		return ""
	}
	label := fmt.Sprintf("%d entries", len(feed.Entries))
	if len(feed.Entries) == 1 {
		label = "1 entry"
	}
	if m.loading {
		label += " · loading"
	}
	return label
}

func (m opdsModel) hintRow(width int) string {
	if m.addMode {
		return hintLine(width,
			keyHint{"enter", "add"},
			keyHint{"esc", "cancel"},
		)
	}
	return hintLine(width,
		keyHint{"tab", "sources"},
		keyHint{"enter", "open"},
		keyHint{"backspace", "back"},
		keyHint{"r", "reload"},
		keyHint{"a", "add catalog"},
	)
}

func (m opdsModel) bodyRows(width int) []string {
	const indent = "  "
	if m.addMode {
		return []string{
			"",
			labelStyle.Render(indent + "Catalog URL"),
			indent + m.addInput.View(),
			"",
			mutedStyle.Render(indent + "The catalog name is the URL host."),
		}
	}
	if len(m.stack) == 0 {
		if m.err != nil && len(m.catalogs) == 0 {
			rows := []string{"", errorStyle.Render(indent + "Could not load the catalog list")}
			for _, line := range wrapText(m.err.Error(), max(width-len(indent), 1)) {
				rows = append(rows, textStyle.Render(indent+line))
			}
			return rows
		}
		if len(m.catalogs) == 0 {
			return []string{
				"",
				mutedStyle.Render(indent + "No catalogs yet."),
				mutedStyle.Render(indent + "Press a to add a catalog."),
			}
		}
		return m.catalogRows(width)
	}
	top := m.stack[len(m.stack)-1]
	if m.loading && top.feed == nil {
		return []string{"", mutedStyle.Render(indent + "Loading feed…")}
	}
	if m.err != nil {
		rows := []string{"", errorStyle.Render(indent + "Could not load this feed")}
		for _, line := range wrapText(m.err.Error(), max(width-len(indent), 1)) {
			rows = append(rows, textStyle.Render(indent+line))
		}
		rows = append(rows, mutedStyle.Render(indent+"Press r to retry or backspace to go back."))
		return rows
	}
	if top.feed == nil {
		return []string{"", mutedStyle.Render(indent + "Loading feed…")}
	}
	if len(top.feed.Entries) == 0 {
		return []string{
			"",
			mutedStyle.Render(indent + "This feed has no entries."),
			mutedStyle.Render(indent + "Press backspace to go back."),
		}
	}
	return m.entryRows(width, top.feed)
}

func (m opdsModel) catalogRows(width int) []string {
	capacity := m.listCapacity()
	start := scrollWindow(m.scroll, m.cursor, len(m.catalogs), capacity)
	end := min(start+capacity, len(m.catalogs))
	rows := make([]string, 0, (end-start)*opdsRowHeight)
	for i := start; i < end; i++ {
		catalog := m.catalogs[i]
		name := truncate(cleanBookText(displayTitle(catalog.Name)), max(width-4, 1))
		urlText := truncate(catalog.URL, max(width-4, 1))
		if i == m.cursor {
			rows = append(rows,
				selectedMark.Render("› ")+selectedStyle.Width(width-2).Render(name),
				selectedMark.Render("  ")+selectedMeta.Width(width-2).Render("  "+urlText),
			)
		} else {
			rows = append(rows,
				"  "+textStyle.Render(name),
				mutedStyle.Render("    "+urlText),
			)
		}
	}
	return rows
}

func (m opdsModel) entryRows(width int, feed *opds.Feed) []string {
	capacity := m.listCapacity()
	start := scrollWindow(m.scroll, m.cursor, len(feed.Entries), capacity)
	end := min(start+capacity, len(feed.Entries))
	rows := make([]string, 0, (end-start)*opdsRowHeight)
	for i := start; i < end; i++ {
		entry := feed.Entries[i]
		icon := "  "
		if _, ok := entry.DownloadLink(); ok {
			icon = "↓ "
		} else if _, ok := entry.SubfeedLink(); ok {
			icon = "› "
		}
		title := truncate(cleanBookText(displayTitle(entry.Title)), max(width-4, 1))
		meta := truncate(joinNonEmpty(" · ", entry.Author, entry.Summary), max(width-4, 1))
		if i == m.cursor {
			rows = append(rows,
				selectedMark.Render("› ")+selectedStyle.Width(width-2).Render(icon+title),
				selectedMark.Render("  ")+selectedMeta.Width(width-2).Render("  "+meta),
			)
		} else {
			rows = append(rows,
				"  "+mutedStyle.Render(icon)+textStyle.Render(title),
				mutedStyle.Render("    "+meta),
			)
		}
	}
	return rows
}
