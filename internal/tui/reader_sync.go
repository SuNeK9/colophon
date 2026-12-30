package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/api"
	"github.com/aliefe04/colophon/internal/memory"
	"github.com/aliefe04/colophon/internal/reader"
	"github.com/aliefe04/colophon/internal/state"
)

// defaultCloudTimeout bounds each native request a reading session makes. A new
// reader starts with it.
const defaultCloudTimeout = 30 * time.Second

// cloudNoteRows is how many body rows a Cloud status may take.
const cloudNoteRows = 2

// cloudStatus is a Cloud status for the reader. body is what the body shows.
// brief takes its place when body needs more than cloudNoteRows rows, and help
// is the full text that the help view shows.
type cloudStatus struct {
	body  string
	brief string
	help  string
	isErr bool
}

// syncPhase is where a reading session stands with Cloud.
type syncPhase int

const (
	// phaseIdle means no request is in flight and no prompt is open.
	phaseIdle syncPhase = iota
	// phaseSyncing means a request is in flight. Keys wait, except ctrl+c.
	phaseSyncing
	// phaseConflict means Cloud changed since the session began. The user
	// chooses what happens next.
	phaseConflict
	// phaseFailed means Cloud could not be updated. The local save is kept, and
	// the user retries or leaves it on this device.
	phaseFailed
)

// attach gives the reader its book's Cloud link. start is the place the session
// opens at, or nil when it opens at the beginning. Leaving at that place without
// moving never rewrites Cloud. An exact Cloud bookmark is only confirmed as Cloud
// holds it. An approximate one, estimated from a percentage, is never sent.
func (m *readerModel) attach(link *cloudLink, start *resumePoint) {
	m.cloud = link
	m.startChapter = m.chapterIdx
	m.startLine = m.lineOffset
	m.startWithinLine = m.withinLineOffset
	m.startWithinPart = m.withinLinePart
	fromCloud := start != nil && start.source == sourceCloud
	m.startApprox = fromCloud && start.approx
	m.startExact = fromCloud && !start.approx
}

// saveLocal saves the current place on this device. On failure it shows the
// error and returns false. Nothing is then sent to Cloud.
func (m *readerModel) saveLocal() bool {
	if err := reader.SavePosition(m.position()); err != nil {
		m.setStatus(fmt.Sprintf("Position not saved: %v", err), true)
		return false
	}
	_ = state.SaveLast(state.LastBook{
		BookID:       m.bookHash,
		BookTitle:    m.bookTitle,
		Author:       m.author,
		ChapterTitle: m.currentChapterTitle(),
		Percent:      m.percent(),
	})
	return true
}

// ensureMem makes sure the reader has a memory store.
func (m *readerModel) ensureMem() {
	if m.mem == nil {
		m.mem = &memory.Store{}
	}
}

// saveMemory writes the memory store and ignores invalid book ID errors.
func (m *readerModel) saveMemory() {
	if m.mem == nil {
		return
	}
	_ = m.mem.Save(m.bookHash)
}

// readerTickMsg keeps the reading-time counter up to date while a book is open.
type readerTickMsg struct {
	bookHash string
}

const readerTickInterval = 30 * time.Second

func readerTickCmd(bookHash string) tea.Cmd {
	return tea.Tick(readerTickInterval, func(time.Time) tea.Msg {
		return readerTickMsg{bookHash: bookHash}
	})
}

// onTick records the elapsed reading seconds and schedules the next tick.
func (m readerModel) onTick(msg readerTickMsg) (tea.Model, tea.Cmd) {
	if msg.bookHash != m.bookHash {
		return m, nil
	}
	now := time.Now()
	if m.lastTick.IsZero() {
		if m.sessionStart.IsZero() {
			m.lastTick = now
		} else {
			m.lastTick = m.sessionStart
		}
	}
	elapsed := int(now.Sub(m.lastTick).Seconds())
	m.ensureMem()
	if elapsed > 0 {
		m.mem.Stats.Seconds += elapsed
	}
	m.mem.Stats.LastRead = now.UTC().Truncate(time.Second)
	m.lastTick = now
	m.saveMemory()
	next := readerTickCmd(m.bookHash)
	if cmd := m.pushKosync(); cmd != nil {
		return m, tea.Batch(next, cmd)
	}
	return m, next
}

// finishSession records the remaining reading time and one session. It runs
// at most once per reader session.
func (m *readerModel) finishSession() {
	if m.sessionRecorded {
		return
	}
	m.sessionRecorded = true
	now := time.Now()
	m.ensureMem()
	ref := m.lastTick
	if ref.IsZero() {
		ref = m.sessionStart
	}
	if !ref.IsZero() {
		if elapsed := int(now.Sub(ref).Seconds()); elapsed >= 1 {
			m.mem.Stats.Seconds += elapsed
		}
	}
	m.mem.Stats.Sessions++
	m.mem.Stats.LastRead = now.UTC().Truncate(time.Second)
	m.lastTick = now
	m.saveMemory()
}

// currentChapterTitle returns the trimmed chapter title. A book with several
// untitled chapters falls back to its chapter number; a single chapter has no
// title.
func (m *readerModel) currentChapterTitle() string {
	if ch := m.currentChapter(); ch != nil {
		if title := strings.TrimSpace(cleanBookText(ch.Title)); title != "" {
			return title
		}
	}
	if m.content != nil && len(m.content.Chapters) > 1 {
		return fmt.Sprintf("Chapter %d", m.chapterIdx+1)
	}
	return ""
}

// windowTitle names the book, chapter and progress for the terminal title.
func (m *readerModel) windowTitle() string {
	parts := make([]string, 0, 3)
	if title := strings.TrimSpace(m.bookTitle); title != "" {
		parts = append(parts, title)
	}
	if chapter := m.currentChapterTitle(); chapter != "" {
		parts = append(parts, chapter)
	}
	if m.content != nil && len(m.content.Chapters) > 0 {
		parts = append(parts, fmt.Sprintf("%d%%", m.percent()))
	}
	return strings.Join(parts, " · ")
}

// minutesLeftInChapter estimates the reading time left in the current chapter
// at 220 words per minute.
func (m *readerModel) minutesLeftInChapter() int {
	ch := m.currentChapter()
	if ch == nil || len(ch.Lines) == 0 {
		return 0
	}
	m.ensureLayout()
	start := max(m.lineOffset-ch.TitleHeight(), 0)
	if len(m.layout.rows) > 0 {
		row := m.layout.rows[m.rowIndex()]
		if row.chapter == m.chapterIdx {
			if row.title {
				start = 0
			} else if row.photo || row.line >= ch.TitleHeight() {
				start = max(row.line-ch.TitleHeight(), 0)
			}
		}
	}
	start = min(start, len(ch.Lines))
	words := m.wordsFromLine(ch, start)
	if words == 0 {
		return 0
	}
	return max((words+219)/220, 1)
}

func (m *readerModel) wordsFromLine(ch *reader.Chapter, start int) int {
	if m.wordCache != nil {
		c := m.wordCache
		c.mu.Lock()
		if c.content != m.content || c.chapter != m.chapterIdx || len(c.suffix) != len(ch.Lines)+1 {
			suffix := make([]int, len(ch.Lines)+1)
			for i := len(ch.Lines) - 1; i >= 0; i-- {
				suffix[i] = suffix[i+1] + countWords(ch.Lines[i])
			}
			c.content, c.chapter, c.suffix = m.content, m.chapterIdx, suffix
		}
		if start < 0 {
			start = 0
		}
		if start > len(ch.Lines) {
			start = len(ch.Lines)
		}
		words := c.suffix[start]
		c.mu.Unlock()
		return words
	}
	words := 0
	for _, line := range ch.Lines[start:] {
		words += countWords(line)
	}
	return words
}

// countWords counts whitespace-separated fields without allocating a slice.
func countWords(s string) int {
	count := 0
	inWord := false
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			i++
			if c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r' {
				inWord = false
			} else if !inWord {
				count++
				inWord = true
			}
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			count++
			inWord = true
		}
	}
	return count
}

// target returns the EPUB pointer and percentage for the current place. ok is
// false when the place has no exact EPUB location.
func (m readerModel) target() (cloudTarget, bool) {
	m.ensureLayout()
	if len(m.layout.rows) > 0 {
		row := m.layout.rows[m.rowIndex()]
		if row.photo {
			pointer := m.content.Chapters[row.chapter].Images[row.imageIndex].Pointer
			return cloudTarget{pointer: pointer, percent: m.percent()}, pointer != ""
		}
	}
	pointer, ok := m.content.PointerAt(m.chapterIdx, m.lineOffset)
	return cloudTarget{pointer: pointer, percent: m.percent()}, ok
}

// unmoved reports whether the reader is still at the place the session opened at.
func (m readerModel) unmoved() bool {
	return m.chapterIdx == m.startChapter && m.lineOffset == m.startLine && m.withinLineOffset == m.startWithinLine && m.withinLinePart == m.startWithinPart
}

// reqID returns the identity of the session's current request.
func (m readerModel) reqID() requestID {
	return requestID{session: m.session, gen: m.gen}
}

// invalidate ends the request in flight, if any. Its context is cancelled, and
// its result is ignored when it arrives. Nothing is written by it.
func (m *readerModel) invalidate() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.gen++
	m.refreshing = false
}

// setNote shows a Cloud status.
func (m *readerModel) setNote(body, brief, help string, isErr bool) {
	m.note = &cloudStatus{body: body, brief: brief, help: help, isErr: isErr}
}

// startRefresh begins the background read of Cloud that a session makes when it
// opens. Only an EPUB with a Cloud link is read, and only while no other read is
// in flight. The result arrives as refreshMsg. The place the reader shows does
// not change, and nothing is written.
func (m readerModel) startRefresh() (readerModel, tea.Cmd) {
	if m.cloud == nil || !m.cloud.epub || m.refreshing || m.phase != phaseIdle {
		return m, nil
	}
	m.invalidate()
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.refreshing = true
	m.setNote("Checking Cloud…", "Checking Cloud…",
		"Checking Cloud. The saved position is shown until Cloud answers.", false)
	return m, refreshCmd(ctx, m.cloud, m.cloudTimeout, m.reqID())
}

// reviewCloud is the C key. With a changed Cloud position waiting, it opens the
// conflict prompt, so the user chooses what happens. Otherwise it checks Cloud
// again. It does nothing while a request is in flight or a prompt is open.
func (m readerModel) reviewCloud() (tea.Model, tea.Cmd) {
	if m.phase != phaseIdle || m.cloud == nil || !m.cloud.epub {
		return m, nil
	}
	if m.offer == nil {
		return m.startRefresh()
	}
	cur := *m.offer
	m.offer = nil
	m.conflict = &cur
	m.phase = phaseConflict
	m.note = nil
	m.setStatus(fmt.Sprintf("Cloud changed elsewhere (now %d%%); nothing sent", cur.percent), true)
	return m, nil
}

// leave ends the session on q or esc. The place is saved on this device first.
// Only then is it sent to Cloud. Any Cloud read still in flight is ended first,
// so its result cannot change the session. When Cloud cannot be updated, the
// session ends with a notice that says why.
func (m readerModel) leave() (tea.Model, tea.Cmd) {
	if !m.saveLocal() {
		return m, nil
	}
	m.finishSession()
	m.invalidate()
	m.note = nil
	extra := m.pushKosync()
	if !m.prefs.CloudSync {
		return m, batchCmd(extra, leaveCmd(m.bookHash, nil, "Saved locally; Cloud sync is disabled in settings", false))
	}
	if m.cloud == nil {
		return m, batchCmd(extra, leaveCmd(m.bookHash, nil, "", false))
	}
	if !m.cloud.epub {
		return m, batchCmd(extra, leaveCmd(m.bookHash, nil, "Saved on this device only; TXT books are not synced to Cloud", false))
	}
	if m.startExact && m.unmoved() {
		// The place is still the exact Cloud bookmark. Nothing is written. Cloud is
		// read again only to confirm that it still holds that bookmark.
		m.phase = phaseSyncing
		m.setStatus("Checking Cloud…", false)
		return m, batchCmd(extra, confirmCmd(m.cloud, m.cloudTimeout, m.reqID()))
	}
	target, ok := m.target()
	switch {
	case !ok:
		return m, batchCmd(extra, leaveCmd(m.bookHash, nil, "Saved on this device only; this passage has no exact EPUB location", true))
	case m.startApprox && m.unmoved():
		return m, batchCmd(extra, leaveCmd(m.bookHash, nil, "Saved on this device only; the Cloud bookmark was not located exactly", true))
	}
	m.phase = phaseSyncing
	m.setStatus("Syncing to Cloud…", false)
	return m, batchCmd(extra, syncCmd(m.cloud, target, m.cloud.baseline, m.cloudTimeout, m.reqID()))
}

// onSync applies the result of an attempt to sync. A confirmed sync ends the
// session. A changed Cloud position opens the conflict prompt. A failure opens
// the failed prompt, and the local save stays.
func (m readerModel) onSync(msg syncResultMsg) (tea.Model, tea.Cmd) {
	if m.cloud == nil || msg.bookHash != m.bookHash || msg.req != m.reqID() {
		return m, nil
	}
	m.phase = phaseIdle
	m.note = nil
	m.offer = nil
	switch msg.outcome {
	case syncConfirmed:
		link := *m.cloud
		link.baseline = msg.cloud
		m.cloud = &link
		cloud := msg.cloud
		return m, leaveCmd(m.bookHash, &cloud, fmt.Sprintf("Synced to Cloud: %d%%", cloud.percent), false)
	case syncChanged:
		cur := msg.cloud
		m.conflict = &cur
		m.phase = phaseConflict
		m.setStatus(fmt.Sprintf("Cloud changed elsewhere (now %d%%); nothing sent", cur.percent), true)
	default:
		m.syncErr = msg.err
		m.phase = phaseFailed
		m.setStatus(fmt.Sprintf("Not synced to Cloud: %v", msg.err), true)
	}
	return m, nil
}

// onRefresh applies the background read of Cloud. Only the current request is
// applied, so a read that was cancelled or replaced is ignored. A position that
// matches the baseline confirms it, and the reader keeps its place. A different
// position is only offered: the reader does not move, and the baseline stays as
// it was, so a later write is still checked against Cloud.
func (m readerModel) onRefresh(msg refreshMsg) (tea.Model, tea.Cmd) {
	if m.cloud == nil || msg.req != m.reqID() {
		return m, nil
	}
	m.invalidate()
	if msg.err != nil {
		body, brief, help := refreshFailure(msg.err)
		m.setNote(body, brief, help, true)
		return m, nil
	}
	fresh := msg.cloud
	if fresh.confirms(m.cloud.baseline) {
		link := *m.cloud
		link.baseline = fresh
		m.cloud = &link
		m.offer = nil
		m.note = nil
		m.setStatus("Cloud checked: position unchanged", false)
		return m, nil
	}
	m.offer = &fresh
	m.setNote("Cloud has another position. C:review", "Cloud moved. C:review",
		"Cloud has another position. Nothing was moved or sent. C:review", false)
	return m, nil
}

// refreshFailure says, in short and in full, why Cloud could not be read when a
// session opened. Both say the saved position is still shown, and both name the
// key that retries.
func refreshFailure(err error) (body, brief, help string) {
	if isTimeout(err) {
		return "Cloud timed out. C:retry", "Cloud timed out. C:retry",
			"Cloud timed out. Reading saved position. C:retry"
	}
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		reason := fmt.Sprintf("HTTP %d", httpErr.Status)
		return fmt.Sprintf("Cloud unavailable (%s). C:retry", reason),
			fmt.Sprintf("Cloud error (%s). C:retry", reason),
			fmt.Sprintf("Cloud unavailable (%v). Reading saved position. C:retry", err)
	}
	return "Cloud unavailable. C:retry", "Cloud error. C:retry",
		fmt.Sprintf("Cloud unavailable (%v). Reading saved position. C:retry", err)
}

// isTimeout reports whether err is a request that ran out of time.
func isTimeout(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout())
}

// onReload loads a Cloud position read again into the reader and makes it the
// baseline. The place is saved on this device. An unlocatable Cloud position is
// loaded as an estimate from its percentage, and is reported as one.
func (m readerModel) onReload(msg cloudReloadMsg) (tea.Model, tea.Cmd) {
	if m.cloud == nil || msg.bookHash != m.bookHash || msg.req != m.reqID() {
		return m, nil
	}
	if msg.err != nil {
		m.phase = phaseConflict
		m.setStatus(fmt.Sprintf("Could not load the Cloud position: %v", msg.err), true)
		return m, nil
	}

	m.phase = phaseIdle
	m.conflict = nil
	m.offer = nil
	m.note = nil
	m.content = msg.content
	m.wordCache = &wordCountCache{chapter: -1}
	approx := msg.bm.Err != nil
	if approx {
		m.chapterIdx, m.lineOffset = m.content.LocateFraction(msg.cloud.percent)
	} else {
		m.chapterIdx, m.lineOffset = msg.bm.Chapter, msg.bm.LineOffset
	}
	m.clampLineOffset()
	m.withinLineOffset = 0
	m.withinLinePart = 0
	m.ensureLayout()
	if !approx && msg.bm.IsImage {
		m.locateImage(msg.bm.Chapter, msg.bm.ImageIndex)
	}
	link := *m.cloud
	link.baseline = msg.cloud
	m.cloud = &link
	m.startChapter, m.startLine, m.startApprox = m.chapterIdx, m.lineOffset, approx
	m.startWithinLine = m.withinLineOffset
	m.startWithinPart = m.withinLinePart
	m.startExact = !approx

	if !m.saveLocal() {
		return m, nil
	}
	if approx {
		m.setStatus(fmt.Sprintf("Cloud bookmark not located exactly; showing about %d%%", msg.cloud.percent), false)
	} else {
		m.setStatus(fmt.Sprintf("Loaded the Cloud position (%d%%)", m.percent()), false)
	}
	return m, nil
}

// promptKey handles the keys of the open Cloud prompt. ok is false when the key
// is not one of them, so the reader handles it as usual. Scrolling keys are
// never prompt keys.
//
//	o  overwrite Cloud with this passage (conflict only; re-checked before send)
//	c  load the Cloud position (conflict only)
//	l  keep the place on this device only, and leave
//	r  retry the sync (failed only)
//	enter  keep reading without sending
func (m readerModel) promptKey(key string) (readerModel, tea.Cmd, bool) {
	inPrompt := m.phase == phaseConflict || m.phase == phaseFailed
	switch {
	case m.phase == phaseConflict && key == "o" && m.conflict != nil:
		if !m.prefs.CloudSync {
			m.setStatus("Cloud sync is disabled. l saves locally", true)
			return m, nil, true
		}
		if !m.saveLocal() {
			return m, nil, true
		}
		target, ok := m.target()
		if !ok {
			m.setStatus("This passage has no exact EPUB location to send", true)
			return m, nil, true
		}
		m.invalidate()
		m.phase = phaseSyncing
		m.setStatus("Overwriting Cloud with this passage…", false)
		return m, syncCmd(m.cloud, target, *m.conflict, m.cloudTimeout, m.reqID()), true

	case m.phase == phaseConflict && key == "c" && m.conflict != nil:
		m.invalidate()
		m.phase = phaseSyncing
		m.setStatus("Loading the Cloud position…", false)
		return m, reloadCmd(m.cloud, *m.conflict, m.reqID()), true

	case inPrompt && key == "l":
		if !m.saveLocal() {
			return m, nil, true
		}
		m.finishSession()
		m.invalidate()
		extra := m.pushKosync()
		return m, batchCmd(extra, leaveCmd(m.bookHash, nil, "Saved on this device only; Cloud was not updated", true)), true

	case m.phase == phaseFailed && key == "r":
		next, cmd := m.leave()
		return next.(readerModel), cmd, true

	case inPrompt && key == "enter":
		m.phase = phaseIdle
		m.conflict = nil
		m.syncErr = nil
		m.setStatus("Not synced to Cloud; q syncs again", true)
		return m, nil, true
	}
	return m, nil, false
}

// fullPromptWidth is the narrowest reading column that shows the full prompt
// descriptions, the column a 40-column terminal gives.
const fullPromptWidth = 36

// promptTextRows is how many body rows the full prompt leaves for the text.
const promptTextRows = 2

// promptRows lists the open Cloud prompt within width and rows. The full
// prompt is used when the body has room for it plus promptTextRows of text.
// Otherwise a compact prompt keeps every action in view, with no blank row.
// With no prompt open, it lists the Cloud status instead. It is empty when there
// is neither.
func (m readerModel) promptRows(width, rows int) []string {
	var full, compact []string
	switch m.phase {
	case phaseConflict:
		if m.conflict == nil {
			return nil
		}
		full = []string{
			"",
			fmt.Sprintf("Cloud now holds %d%% from another device. Nothing was sent.", m.conflict.percent),
			"  o  overwrite Cloud with this passage",
			"  c  load the Cloud position",
			"  l  keep this place on this device only, then leave",
			"  enter  keep reading without sending",
		}
		compact = []string{
			fmt.Sprintf("Not sent: %d%%", m.conflict.percent),
			"o send c load",
			"l local ↵ read",
		}
	case phaseFailed:
		full = []string{
			"",
			fmt.Sprintf("Cloud sync failed: %v", m.syncErr),
			"  r  retry",
			"  l  keep this place on this device only, then leave",
			"  enter  keep reading without sending",
		}
		compact = []string{
			"Sync failed",
			"r retry l local",
			"↵ keep reading",
		}
	default:
		return m.cloudRows(width)
	}
	lines := compact
	if width >= fullPromptWidth && len(full)+promptTextRows <= rows {
		lines = full
	}
	out := make([]string, 0, len(lines))
	for _, row := range lines {
		out = append(out, mutedStyle.Render(truncate(row, width)))
	}
	return out
}

// cloudRows lists the Cloud status while no prompt is open. The body text is
// used when it fits in cloudNoteRows rows, and the brief text otherwise, so the
// key that acts on the status stays in view.
func (m readerModel) cloudRows(width int) []string {
	if m.note == nil {
		return nil
	}
	rows := wrapText(m.note.body, width)
	if len(rows) > cloudNoteRows {
		rows = wrapText(m.note.brief, width)
	}
	if len(rows) > cloudNoteRows {
		rows = rows[:cloudNoteRows]
	}
	render := mutedStyle.Render
	if m.note.isErr {
		render = errorStyle.Render
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, render(truncate(row, width)))
	}
	return out
}
