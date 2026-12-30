package tui

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/library"
	"github.com/aliefe04/colophon/internal/reader"
)

const (
	// shelfRowHeight is the number of rows one book takes in the shelf list.
	shelfRowHeight = 4
	// shelfCompactHeight is the number of rows one book takes in compact mode.
	shelfCompactHeight = 2
	// shelfCoverWidth and shelfCoverHeight are the cover thumbnail cell area.
	shelfCoverWidth  = 8
	shelfCoverHeight = 4
	// shelfHeaderRows and shelfFooterRows are the chrome rows outside the list.
	shelfHeaderRows = 2
	shelfFooterRows = 3
)

type coverCacheEntry struct {
	img image.Image
	err error
}

type shelfModel struct {
	dirs          []string
	entries       []library.Entry
	filtered      []library.Entry
	percents      map[string]int
	covers        map[string]coverCacheEntry
	cursor        int
	scrollOffset  int
	filter        string
	filterMode    bool
	addMode       bool
	addInput      textinput.Model
	sortOrder     string
	compactLib    bool
	statusMsg     string
	statusIsError bool
	err           error
	loading       bool
	width         int
	height        int
}

func newShelfModel(dirs []string, prefs config.Preferences) shelfModel {
	sortOrder := prefs.LibrarySort
	if sortOrder == "" {
		sortOrder = "recent"
	}
	m := shelfModel{
		dirs:       append([]string(nil), dirs...),
		percents:   make(map[string]int),
		covers:     make(map[string]coverCacheEntry),
		sortOrder:  sortOrder,
		compactLib: prefs.CompactLibrary,
		loading:    true,
	}
	m.addInput = textinput.New()
	m.addInput.Placeholder = "~/Books or /path/to/books"
	styles := m.addInput.Styles()
	styles.Focused.Prompt = accentStyle
	styles.Blurred.Prompt = accentStyle
	m.addInput.SetStyles(styles)
	m.addInput.SetWidth(40)
	return m
}

func (m shelfModel) Init() tea.Cmd {
	return m.loadCmd()
}

type shelfLoadedMsg struct {
	entries []library.Entry
	err     error
}

type shelfAddDirRequest struct {
	dir string
}

type shelfAddedMsg struct {
	dir     string
	saveErr error
}

func (m shelfModel) loadCmd() tea.Cmd {
	dirs := append([]string(nil), m.dirs...)
	return func() tea.Msg {
		entries, err := library.Scan(dirs)
		return shelfLoadedMsg{entries: entries, err: err}
	}
}

// openShelfEntryCmd loads a local book and reports it as an OpenBookMsg.
func openShelfEntryCmd(entry library.Entry) tea.Cmd {
	return func() tea.Msg {
		content, err := reader.LoadFile(entry.Path)
		if err != nil {
			return OpenBookMsg{Err: fmt.Errorf("open %s: %w", displayTitle(entry.Title), err), Origin: screenShelf}
		}
		if content == nil || content.TotalLines() == 0 {
			return OpenBookMsg{Err: fmt.Errorf("open %s: book has no readable content", displayTitle(entry.Title)), Origin: screenShelf}
		}
		pos, posErr := reader.LoadPosition(entry.ID)
		if pos != nil {
			pos.ApplyMigration(content)
		}
		savedAt, _ := reader.SavedAt(entry.ID)
		title := entry.Title
		if title == "" {
			title = content.Title
		}
		if title == "" {
			title = filepath.Base(entry.Path)
		}
		return OpenBookMsg{
			Content:         content,
			BookHash:        entry.ID,
			BookTitle:       title,
			BookAuthor:      entry.Author,
			BookPath:        entry.Path,
			Position:        pos,
			PositionErr:     posErr,
			PositionSavedAt: savedAt,
			Origin:          screenShelf,
		}
	}
}

func (m shelfModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		w, _ := termSize(m.width, m.height)
		m.addInput.SetWidth(min(max(w-8, 10), 50))
		m.adjustScroll()
		return m, nil

	case tea.KeyPressMsg:
		if m.filterMode {
			return m.handleFilterKey(msg)
		}
		if m.addMode {
			return m.handleAddKey(msg)
		}
		return m.handleKey(msg)

	case tea.PasteMsg:
		if m.filterMode {
			m.filter += printableRunes([]rune(msg.Content))
			m.applyFilter()
			return m, nil
		}
		if m.addMode {
			var cmd tea.Cmd
			m.addInput, cmd = m.addInput.Update(msg)
			return m, cmd
		}
		return m, nil

	case shelfLoadedMsg:
		m.loading = false
		m.err = msg.err
		if msg.err != nil {
			m.setStatus(fmt.Sprintf("Scan failed: %v", msg.err), true)
		} else {
			m.setStatus("", false)
		}
		prevPath := ""
		if e, ok := m.selectedEntry(); ok {
			prevPath = e.Path
		}
		m.entries = msg.entries
		if m.sortOrder == "" {
			m.sortOrder = "recent"
		}
		library.Sort(m.entries, m.sortOrder)
		m.filtered = filterEntries(m.entries, m.filter)
		m.refreshProgress()
		if prevPath != "" {
			for i, e := range m.filtered {
				if e.Path == prevPath {
					m.cursor = i
					break
				}
			}
		}
		m.cursor = min(m.cursor, max(len(m.filtered)-1, 0))
		m.adjustScroll()
		return m, nil

	case shelfAddedMsg:
		if msg.dir != "" && !slices.Contains(m.dirs, msg.dir) {
			m.dirs = append(m.dirs, msg.dir)
		}
		if msg.saveErr != nil {
			m.setStatus(fmt.Sprintf("Could not save folder: %v", msg.saveErr), true)
		} else {
			m.setStatus("Added folder: "+msg.dir, false)
		}
		m.loading = true
		return m, m.loadCmd()

	case readerLeftMsg:
		if msg.notice != "" {
			m.setStatus(msg.notice, msg.noticeErr)
		} else if !m.statusIsError {
			m.setStatus("", false)
		}
		m.refreshProgress()
		return m, nil

	case OpenBookMsg:
		if msg.Err != nil {
			m.setStatus(fmt.Sprintf("Open failed: %v", msg.Err), true)
		}
		return m, nil

	case openCancelledMsg:
		if !m.statusIsError {
			m.setStatus("", false)
		}
		return m, nil
	}
	return m, nil
}

func (m *shelfModel) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsError = isErr
}

func (m *shelfModel) refreshProgress() {
	pcts := make(map[string]int, len(m.entries))
	for _, e := range m.entries {
		pos, err := reader.LoadPosition(e.ID)
		if err == nil && pos != nil {
			pcts[e.ID] = pos.Percent
		}
	}
	m.percents = pcts
}

func (m shelfModel) selectedEntry() (library.Entry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return library.Entry{}, false
	}
	return m.filtered[m.cursor], true
}

func filterEntries(entries []library.Entry, query string) []library.Entry {
	if query == "" {
		return entries
	}
	needle := strings.ToLower(query)
	out := make([]library.Entry, 0, len(entries))
	for _, e := range entries {
		if containsFold(e.Title, needle) || containsFold(e.Author, needle) {
			out = append(out, e)
		}
	}
	return out
}

func containsFold(s, needle string) bool {
	if isASCIIString(s) && isASCIIString(needle) {
		return containsFoldASCII(s, needle)
	}
	return strings.Contains(strings.ToLower(s), needle)
}

func isASCIIString(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func containsFoldASCII(s, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	for i := 0; i+len(needle) <= len(s); i++ {
		j := 0
		for ; j < len(needle); j++ {
			c := s[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != needle[j] {
				break
			}
		}
		if j == len(needle) {
			return true
		}
	}
	return false
}

func (m *shelfModel) applyFilter() {
	m.filtered = filterEntries(m.entries, m.filter)
	m.cursor = 0
	m.scrollOffset = 0
}

func (m *shelfModel) resort() {
	selectedPath := ""
	if e, ok := m.selectedEntry(); ok {
		selectedPath = e.Path
	}
	if m.sortOrder == "" {
		m.sortOrder = "recent"
	}
	library.Sort(m.entries, m.sortOrder)
	m.filtered = filterEntries(m.entries, m.filter)
	if selectedPath != "" {
		for i, e := range m.filtered {
			if e.Path == selectedPath {
				m.cursor = i
				break
			}
		}
	}
	m.cursor = min(m.cursor, max(len(m.filtered)-1, 0))
	m.adjustScroll()
}

func (m shelfModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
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
		m.cursor = max(len(m.filtered)-1, 0)
		m.adjustScroll()

	case "pgup":
		m.cursor = max(m.cursor-m.listCapacity(), 0)
		m.adjustScroll()

	case "pgdown":
		m.cursor = min(m.cursor+m.listCapacity(), max(len(m.filtered)-1, 0))
		m.adjustScroll()

	case "enter":
		if e, ok := m.selectedEntry(); ok {
			m.setStatus("Opening "+displayTitle(e.Title)+"…", false)
			return m, openShelfEntryCmd(e)
		}

	case "/":
		m.filterMode = true
		m.filter = ""
		m.applyFilter()

	case "s":
		m.cycleSort()
		return m, nil

	case "r":
		m.loading = true
		m.err = nil
		m.setStatus("", false)
		return m, m.loadCmd()

	case "a":
		m.addMode = true
		m.addInput.SetValue("")
		m.addInput.Focus()
		m.setStatus("", false)
		return m, textinput.Blink
	}
	return m, nil
}

func (m *shelfModel) cycleSort() {
	sorts := config.LibrarySorts
	i := 0
	for idx, name := range sorts {
		if name == m.sortOrder {
			i = idx
			break
		}
	}
	m.sortOrder = sorts[(i+1)%len(sorts)]
	m.resort()
	m.setStatus("Sorted by "+m.sortOrder, false)
}

func (m shelfModel) handleFilterKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filterMode = false
		m.filter = ""
		m.applyFilter()
		return m, nil
	case "/":
		m.filterMode = false
		m.applyFilter()
		return m, nil
	case "enter":
		m.filterMode = false
		return m, nil
	case "backspace":
		m.filter = dropLastRune(m.filter)
		m.applyFilter()
		return m, nil
	}

	switch {
	case msg.Code == tea.KeySpace || msg.String() == "space":
		m.filter += " "
	case msg.Text != "":
		m.filter += printableRunes([]rune(msg.Text))
	default:
		return m, nil
	}
	m.applyFilter()
	return m, nil
}

func (m shelfModel) handleAddKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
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
		m.addMode = false
		m.addInput.Blur()
		if raw == "" {
			return m, nil
		}
		dir := filepath.Clean(expandHome(raw))
		if !slices.Contains(m.dirs, dir) {
			m.dirs = append(m.dirs, dir)
		}
		return m, func() tea.Msg {
			return shelfAddDirRequest{dir: dir}
		}
	}
	var cmd tea.Cmd
	m.addInput, cmd = m.addInput.Update(msg)
	return m, cmd
}

// expandHome expands a leading ~ or ~/ to the user's home directory.
func expandHome(path string) string {
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func (m *shelfModel) cursorDown() {
	if m.cursor < len(m.filtered)-1 {
		m.cursor++
	}
	m.adjustScroll()
}

func (m *shelfModel) cursorUp() {
	if m.cursor > 0 {
		m.cursor--
	}
	m.adjustScroll()
}

func (m shelfModel) compact(width int) bool {
	w, _ := termSize(width, m.height)
	return m.compactLib || w < 50
}

func (m shelfModel) rowHeight() int {
	if m.compact(m.width) {
		return shelfCompactHeight
	}
	return shelfRowHeight
}

func (m shelfModel) listCapacity() int {
	_, h := termSize(m.width, m.height)
	return max((h-libraryChromeRows)/m.rowHeight(), 1)
}

func (m *shelfModel) adjustScroll() {
	m.scrollOffset = scrollWindow(m.scrollOffset, m.cursor, len(m.filtered), m.listCapacity())
}

func (m shelfModel) View() tea.View { return tea.NewView(m.render()) }

func (m shelfModel) render() string {
	if tooSmall(m.width, m.height) {
		return tooSmallView(m.width, m.height)
	}
	w, h := termSize(m.width, m.height)
	header := []string{
		sourceTabRow(w, paneLocal, m.countLabel(), true),
		m.filterRow(w),
	}
	footer := []string{
		"",
		statusRow(w, m.statusMsg, m.statusIsError),
		m.hintRow(w),
	}
	return frame(w, h, header, m.bodyRows(w), footer)
}

func (m shelfModel) countLabel() string {
	if len(m.entries) == 0 {
		return ""
	}
	label := fmt.Sprintf("%d books", len(m.entries))
	if len(m.entries) == 1 {
		label = "1 book"
	}
	if m.filter != "" {
		label = fmt.Sprintf("%d of %d", len(m.filtered), len(m.entries))
	}
	if m.loading {
		label += " · scanning"
	}
	return label
}

func (m shelfModel) filterRow(width int) string {
	if m.addMode {
		label := "Add folder: "
		row := mutedRender.render(label) + m.addInput.View() + mutedRender.render("  enter add · esc cancel")
		return fitLine(row, width)
	}
	const label = "Filter: "
	switch {
	case m.filterMode:
		room := max(width-lipgloss.Width(label)-1, 0)
		row := mutedRender.render(label) + textRender.render(fitTail(m.filter, room)) + accentRender.render("▏")
		return fitLine(row+mutedRender.render("  enter keep · esc cancel"), width)
	case m.filter != "":
		room := max(width-lipgloss.Width(label), 0)
		shown := fmt.Sprintf("  %d of %d shown", len(m.filtered), len(m.entries))
		return fitLine(mutedRender.render(label)+textRender.render(fitTail(m.filter, room))+mutedRender.render(shown), width)
	}
	return ""
}

func (m shelfModel) hintRow(width int) string {
	switch {
	case m.addMode:
		return hintLine(width,
			keyHint{"enter", "add"},
			keyHint{"esc", "cancel"},
		)
	case m.filterMode:
		return hintLine(width,
			keyHint{"enter", "keep"},
			keyHint{"esc", "cancel"},
			keyHint{"backspace", "delete"},
		)
	}
	return hintLine(width,
		keyHint{"tab", "sources"},
		keyHint{"enter", "open"},
		keyHint{"/", "filter"},
		keyHint{"s", "sort"},
		keyHint{"r", "rescan"},
		keyHint{"a", "add"},
		keyHint{"S", "settings"},
	)
}

func (m shelfModel) bodyRows(width int) []string {
	const indent = "  "
	switch {
	case m.loading && len(m.entries) == 0:
		return []string{"", mutedStyle.Render(indent + "Scanning your library…")}

	case len(m.entries) == 0 && m.err != nil:
		rows := []string{"", errorStyle.Render(indent + "Could not scan your library")}
		for _, line := range wrapText(m.err.Error(), max(width-len(indent), 1)) {
			rows = append(rows, textStyle.Render(indent+line))
		}
		return rows

	case len(m.entries) == 0:
		rows := []string{"", mutedStyle.Render(indent + "No books found in:")}
		for _, dir := range m.dirs {
			for _, line := range wrapText("  "+dir, max(width-len(indent), 1)) {
				rows = append(rows, mutedStyle.Render(indent+line))
			}
		}
		rows = append(rows, "",
			mutedStyle.Render(truncate(indent+"Press a to add a folder, or 1-3 to switch sources.", width)),
			mutedStyle.Render(truncate(indent+"Run `colophon book.epub` to open a file.", width)),
		)
		return rows

	case len(m.filtered) == 0:
		return []string{
			"",
			mutedStyle.Render(indent + fmt.Sprintf("No books match %q.", m.filter)),
			mutedStyle.Render(indent + "Press / to change the filter."),
		}
	}
	return m.listRows(width)
}

func (m shelfModel) listRows(width int) []string {
	capacity := m.listCapacity()
	start := scrollWindow(m.scrollOffset, m.cursor, len(m.filtered), capacity)
	end := min(start+capacity, len(m.filtered))
	compact := m.compact(width)

	rows := make([]string, 0, (end-start)*m.rowHeight())
	for i := start; i < end; i++ {
		e := m.filtered[i]
		pct, hasPct := m.percents[e.ID]
		rows = append(rows, shelfEntryRows(e, i == m.cursor, width, compact, pct, hasPct)...)
	}
	return rows
}

func shelfEntryRows(e library.Entry, selected bool, width int, compact bool, pct int, hasPct bool) []string {
	title := cleanBookText(displayTitle(e.Title))
	author := e.Author
	if author == "" {
		author = "Unknown author"
	}
	format := strings.ToUpper(e.Format)
	progress := ""
	if hasPct {
		progress = fmt.Sprintf("%d%%", pct)
	}

	if compact {
		title = truncate(title, max(width-4, 1))
		meta := truncate(joinNonEmpty(" · ", author, format, progress), max(width-4, 1))
		if !selected {
			return []string{
				"  " + textRender.render(title),
				mutedRender.render("    " + meta),
			}
		}
		return []string{
			selectedMarkRender.render("› ") + selectedStyle.Width(width-2).Render(title),
			selectedMarkRender.render("  ") + selectedMeta.Width(width-2).Render("  "+meta),
		}
	}

	inner := max(width-2, 1)
	textW := max(inner-shelfCoverWidth, 1)
	title = truncate(title, textW)
	meta := truncate(joinNonEmpty(" · ", author, format), textW)
	if hasPct {
		progress = truncate(progress, textW)
	}
	coverGap := strings.Repeat(" ", shelfCoverWidth)

	if !selected {
		return []string{
			"  " + coverGap + boldRender.render(title),
			"  " + coverGap + mutedRender.render(meta),
			"  " + coverGap + mutedRender.render(progress),
			"  " + coverGap,
		}
	}
	return []string{
		selectedMarkRender.render("› ") + selectedStyle.Width(inner).Render(coverGap+title),
		selectedMarkRender.render("  ") + selectedMeta.Width(inner).Render(coverGap+meta),
		selectedMarkRender.render("  ") + selectedMeta.Width(inner).Render(coverGap+progress),
		selectedMarkRender.render("  ") + selectedMeta.Width(inner).Render(coverGap),
	}
}

// viewImages returns the cover thumbnails Bubble Tea draws over the shelf.
func (m shelfModel) viewImages() []tea.Image {
	if tooSmall(m.width, m.height) || m.filterMode {
		return nil
	}
	if len(m.filtered) == 0 || m.compact(m.width) {
		return nil
	}
	w, h := termSize(m.width, m.height)
	capacity := m.listCapacity()
	start := scrollWindow(m.scrollOffset, m.cursor, len(m.filtered), capacity)
	end := min(start+capacity, len(m.filtered))
	clip := image.Rect(0, shelfHeaderRows, w, max(h-shelfFooterRows, shelfHeaderRows))
	var images []tea.Image
	for i := start; i < end; i++ {
		e := m.filtered[i]
		if e.CoverPath == "" {
			continue
		}
		img := m.cover(e.CoverPath)
		if img == nil {
			continue
		}
		y := shelfHeaderRows + (i-start)*shelfRowHeight
		images = append(images, tea.Image{
			Image:  img,
			Key:    "shelf-cover:" + e.CoverPath,
			X:      2,
			Y:      y,
			Width:  shelfCoverWidth,
			Height: shelfCoverHeight,
			Fit:    tea.FitContain,
			Clip:   &clip,
		})
	}
	return images
}

func (m shelfModel) cover(path string) image.Image {
	if entry, ok := m.covers[path]; ok {
		return entry.img
	}
	img, err := decodeCoverImage(path)
	if m.covers != nil {
		m.covers[path] = coverCacheEntry{img: img, err: err}
	}
	return img
}

func decodeCoverImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}
