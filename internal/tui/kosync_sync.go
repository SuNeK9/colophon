package tui

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/config"
	"github.com/aliefe04/colophon/internal/kosync"
)

const kosyncTimeout = 10 * time.Second

type kosyncSetupMsg struct {
	session  uint64
	bookHash string
	doc      string
	client   *kosync.Client
	err      error
}

type kosyncFetchMsg struct {
	session  uint64
	bookHash string
	progress *kosync.Progress
	ok       bool
	err      error
}

type kosyncPutMsg struct {
	session  uint64
	bookHash string
	err      error
}

// setupKosync prepares KOReader progress sync for this session. It returns nil
// when sync is disabled, unconfigured, or the session has no book file.
func (m *readerModel) setupKosync() tea.Cmd {
	if m.kosync != nil || m.kosyncTried {
		return nil
	}
	m.kosyncTried = true
	if m.bookPath == "" {
		return nil
	}
	settings, err := config.LoadSync()
	if err != nil || !settings.Enabled() {
		return nil
	}
	return kosyncSetupCmd(m.session, m.bookPath, settings, m.bookHash)
}

func kosyncSetupCmd(session uint64, bookPath string, settings config.SyncSettings, bookHash string) tea.Cmd {
	return func() tea.Msg {
		doc, err := kosync.DocumentHash(bookPath)
		if err != nil || doc == "" {
			return kosyncSetupMsg{session: session, bookHash: bookHash, err: err}
		}
		deviceID, err := settings.EnsureDeviceID()
		if err != nil || deviceID == "" {
			deviceID = "colophon"
		}
		client := &kosync.Client{
			BaseURL:  settings.KOReaderURL,
			User:     settings.KOReaderUser,
			Key:      settings.KOReaderKey,
			HTTP:     &http.Client{Timeout: kosyncTimeout},
			Device:   "colophon",
			DeviceID: deviceID,
		}
		return kosyncSetupMsg{session: session, bookHash: bookHash, doc: doc, client: client}
	}
}

func kosyncFetchCmd(session uint64, bookHash string, client *kosync.Client, doc string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), kosyncTimeout)
		defer cancel()
		progress, ok, err := client.GetProgress(ctx, doc)
		return kosyncFetchMsg{session: session, bookHash: bookHash, progress: progress, ok: ok, err: err}
	}
}

// onKosyncSetup stores the client and starts the remote progress read.
func (m readerModel) onKosyncSetup(msg kosyncSetupMsg) (tea.Model, tea.Cmd) {
	if msg.session != m.session || msg.bookHash != m.bookHash {
		return m, nil
	}
	m.kosyncTried = true
	if msg.err != nil || msg.doc == "" || msg.client == nil {
		return m, nil
	}
	m.kosync = msg.client
	m.kosyncDoc = msg.doc
	m.kosyncReady = true
	m.kosyncLastPct = -1
	return m, kosyncFetchCmd(m.session, m.bookHash, msg.client, msg.doc)
}

// onKosyncFetch applies a newer remote position and saves it locally.
func (m readerModel) onKosyncFetch(msg kosyncFetchMsg) (tea.Model, tea.Cmd) {
	if msg.session != m.session || msg.bookHash != m.bookHash {
		return m, nil
	}
	if msg.err != nil || !msg.ok || msg.progress == nil || msg.progress.Percentage <= 0 {
		return m, nil
	}
	remotePct := min(max(int(msg.progress.Percentage*100+0.5), 0), 100)
	remoteAt := time.Unix(msg.progress.Timestamp, 0).UTC()
	if !remoteAt.After(m.localSavedAt) || remotePct == m.percent() {
		return m, nil
	}
	m.pushHistory()
	m.jumpToPercent(remotePct)
	m.kosyncLastPct = remotePct
	if !m.saveLocal() {
		return m, nil
	}
	m.setStatus(fmt.Sprintf("KOReader progress applied: %d%%", remotePct), false)
	m.invalidate()
	m.ensureLayout()
	return m, nil
}

// jumpToPercent moves to a whole-book percentage position.
func (m *readerModel) jumpToPercent(pct int) {
	if m.content == nil || len(m.content.Chapters) == 0 {
		return
	}
	pct = min(max(pct, 0), 100)
	total := 0
	for _, ch := range m.content.Chapters {
		total += len(ch.Lines) + ch.TitleHeight()
	}
	if total <= 0 {
		return
	}
	target := min((pct*total+50)/100, total-1)
	for i, ch := range m.content.Chapters {
		n := len(ch.Lines) + ch.TitleHeight()
		if target < n || i == len(m.content.Chapters)-1 {
			m.chapterIdx = i
			m.lineOffset = min(max(target, 0), max(n-1, 0))
			break
		}
		target -= n
	}
	m.withinLineOffset = 0
	m.withinLinePart = 0
	m.invalidate()
	m.ensureLayout()
}

// pushKosync returns a command that sends the local percentage when it changed.
func (m *readerModel) pushKosync() tea.Cmd {
	if m.kosync == nil || m.kosyncDoc == "" {
		return nil
	}
	pct := m.percent()
	if pct == m.kosyncLastPct {
		return nil
	}
	client, doc := m.kosync, m.kosyncDoc
	progress := kosync.Progress{
		Document:   doc,
		Progress:   strconv.Itoa(pct),
		Percentage: float64(pct) / 100,
		Device:     "colophon",
		DeviceID:   client.DeviceID,
	}
	session, bookHash := m.session, m.bookHash
	m.kosyncLastPct = pct
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), kosyncTimeout)
		defer cancel()
		err := client.PutProgress(ctx, progress)
		return kosyncPutMsg{session: session, bookHash: bookHash, err: err}
	}
}

// onKosyncPut clears the sent percentage after a failed write so it retries.
func (m readerModel) onKosyncPut(msg kosyncPutMsg) (tea.Model, tea.Cmd) {
	if msg.session != m.session || msg.bookHash != m.bookHash {
		return m, nil
	}
	if msg.err != nil {
		m.kosyncLastPct = -1
	}
	return m, nil
}

// batchCmd combines two optional commands.
func batchCmd(a, b tea.Cmd) tea.Cmd {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return tea.Batch(a, b)
}
