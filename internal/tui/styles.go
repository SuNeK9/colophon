package tui

import (
	"image/color"
	"strings"
	"sync"
	"sync/atomic"

	"charm.land/lipgloss/v2"
)

// Palette. Every color has a light and a dark variant; the variant matching
// the terminal background is chosen, so the same theme reads well on both.
// Accent is a restrained warm amber used for the title, selection marker,
// and progress fill. Everything else is neutral.
var (
	colorAccent    color.Color = adaptiveColor("#8A5A0B", "#E2A65A")
	colorText      color.Color = adaptiveColor("#22201C", "#EDE7DA")
	colorMuted     color.Color = adaptiveColor("#6B6459", "#A29A8B")
	colorFaint     color.Color = adaptiveColor("#C3BAA8", "#4B463E")
	colorSelection color.Color = adaptiveColor("#EFE2C4", "#34302A")
	colorSuccess   color.Color = adaptiveColor("#2D6A46", "#86C79F")
	colorError     color.Color = adaptiveColor("#A3281C", "#F09A8E")

	// Reader palette: paper-like body text with sepia chrome.
	colorReadText color.Color = adaptiveColor("#2E2619", "#D9C9A3")
	colorReadDim  color.Color = adaptiveColor("#8A7C62", "#7A6F5A")
)

// Styles are derived from the palette. applyStyles is the only code that sets
// them, so a change to the palette can never miss a style.
var (
	titleStyle    lipgloss.Style
	textStyle     lipgloss.Style
	boldStyle     lipgloss.Style
	mutedStyle    lipgloss.Style
	labelStyle    lipgloss.Style
	faintStyle    lipgloss.Style
	accentStyle   lipgloss.Style
	errorStyle    lipgloss.Style
	successStyle  lipgloss.Style
	keyStyle      lipgloss.Style
	progressFill  lipgloss.Style
	progressEmpty lipgloss.Style

	// Selected list rows: a full-width band with an accent marker.
	selectedStyle lipgloss.Style
	selectedMeta  lipgloss.Style
	selectedMark  lipgloss.Style

	// Reader chrome and body.
	readText      lipgloss.Style
	readDim       lipgloss.Style
	readChapter   lipgloss.Style
	readHeading   lipgloss.Style
	readQuote     lipgloss.Style
	readCite      lipgloss.Style
	readCaption   lipgloss.Style
	readEpigraph  lipgloss.Style
	readPullQuote lipgloss.Style

	readTextRender        cachedStyle
	readChapterCentered   cachedStyle
	readDimCentered       cachedStyle
	readHeadingRender     cachedStyle
	readQuoteRender       cachedStyle
	readCiteCentered      cachedStyle
	readCaptionCentered   cachedStyle
	readEpigraphCentered  cachedStyle
	readPullQuoteCentered cachedStyle

	textRender         cachedStyle
	boldRender         cachedStyle
	mutedRender        cachedStyle
	keyRender          cachedStyle
	accentRender       cachedStyle
	selectedMarkRender cachedStyle

	// Highlight overlays keyed by colour name. The palette is rebuilt by
	// applyStyles so it follows the terminal background.
	highlightColors map[string]color.Color
	highlightStyles map[string]lipgloss.Style
)

// cachedStyle keeps a style's ANSI prefix and suffix so single-line rows
// can be styled without rebuilding the SGR sequences on every render.
type cachedStyle struct {
	style          lipgloss.Style
	prefix, suffix string
	fast           bool
	key            uint64
}

type styleVariantKey struct {
	base   uint64
	italic bool
	bold   bool
	under  bool
	bg     color.Color
}

var (
	styleSeq          atomic.Uint64
	styleVariantMu    sync.Mutex
	styleVariantCache map[styleVariantKey]cachedStyle
)

func newCachedStyle(style lipgloss.Style) cachedStyle {
	one := style.Render("x")
	cached := cachedStyle{style: style, key: styleSeq.Add(1)}
	if i := strings.IndexByte(one, 'x'); i >= 0 && !strings.ContainsAny(one, "\r\n") {
		prefix, suffix := one[:i], one[i+1:]
		if style.Render("xy") == prefix+"xy"+suffix {
			cached.prefix, cached.suffix, cached.fast = prefix, suffix, true
		}
	}
	return cached
}

func (s cachedStyle) variant(italic, bold, under bool, bg color.Color) cachedStyle {
	if !italic && !bold && !under && bg == nil {
		return s
	}
	key := styleVariantKey{base: s.key, italic: italic, bold: bold, under: under, bg: bg}
	styleVariantMu.Lock()
	if v, ok := styleVariantCache[key]; ok {
		styleVariantMu.Unlock()
		return v
	}
	style := s.style
	if italic {
		style = style.Italic(true)
	}
	if bold {
		style = style.Bold(true)
	}
	if under {
		style = style.Underline(true)
	}
	if bg != nil {
		style = style.Background(bg)
	}
	v := newCachedStyle(style)
	if styleVariantCache == nil {
		styleVariantCache = make(map[styleVariantKey]cachedStyle)
	}
	styleVariantCache[key] = v
	styleVariantMu.Unlock()
	return v
}

func (s cachedStyle) render(raw string) string {
	if s.fast && raw != "" && !strings.ContainsAny(raw, "\r\n\t\x1b") {
		return s.prefix + raw + s.suffix
	}
	return s.style.Render(raw)
}

// foreground sets a style foreground only when the palette names a color.
// The terminal theme leaves text uncolored so the terminal default shows.
func foreground(s lipgloss.Style, c color.Color) lipgloss.Style {
	if c == nil {
		return s
	}
	return s.Foreground(c)
}

// background sets a style background only when the palette names a color.
func background(s lipgloss.Style, c color.Color) lipgloss.Style {
	if c == nil {
		return s
	}
	return s.Background(c)
}

func init() { applyStyles() }

// applyStyles rebuilds every style from the current colours. applyTheme calls
// it after changing the palette.
func applyStyles() {
	styleVariantMu.Lock()
	styleVariantCache = nil
	styleVariantMu.Unlock()
	titleStyle = foreground(lipgloss.NewStyle().Bold(true), colorAccent)
	textStyle = foreground(lipgloss.NewStyle(), colorText)
	boldStyle = foreground(lipgloss.NewStyle().Bold(true), colorText)
	mutedStyle = foreground(lipgloss.NewStyle(), colorMuted)
	labelStyle = foreground(lipgloss.NewStyle().Bold(true), colorMuted)
	faintStyle = foreground(lipgloss.NewStyle(), colorFaint)
	accentStyle = foreground(lipgloss.NewStyle(), colorAccent)
	errorStyle = foreground(lipgloss.NewStyle().Bold(true), colorError)
	successStyle = foreground(lipgloss.NewStyle(), colorSuccess)
	keyStyle = foreground(lipgloss.NewStyle().Bold(true), colorText)
	progressFill = foreground(lipgloss.NewStyle(), colorAccent)
	progressEmpty = foreground(lipgloss.NewStyle(), colorFaint)

	selectedStyle = background(foreground(lipgloss.NewStyle().Bold(true), colorText), colorSelection)
	selectedMeta = background(foreground(lipgloss.NewStyle(), colorMuted), colorSelection)
	selectedMark = background(foreground(lipgloss.NewStyle().Bold(true), colorAccent), colorSelection)

	textRender = newCachedStyle(textStyle)
	boldRender = newCachedStyle(boldStyle)
	mutedRender = newCachedStyle(mutedStyle)
	keyRender = newCachedStyle(keyStyle)
	accentRender = newCachedStyle(accentStyle)
	selectedMarkRender = newCachedStyle(selectedMark)

	readText = foreground(lipgloss.NewStyle(), colorReadText)
	readDim = foreground(lipgloss.NewStyle(), colorReadDim)
	readChapter = foreground(lipgloss.NewStyle().Bold(true), colorAccent)
	readHeading = foreground(lipgloss.NewStyle().Bold(true), colorReadText)
	readQuote = foreground(lipgloss.NewStyle().Italic(true), colorReadText)
	readCite = foreground(lipgloss.NewStyle().Italic(true), colorReadDim)
	readCaption = foreground(lipgloss.NewStyle().Italic(true), colorReadDim)
	readEpigraph = foreground(lipgloss.NewStyle().Italic(true), colorReadText)
	readPullQuote = foreground(lipgloss.NewStyle().Bold(true), colorReadText)

	readTextRender = newCachedStyle(readText)
	readChapterCentered = newCachedStyle(readChapter.Align(lipgloss.Center))
	readDimCentered = newCachedStyle(readDim.Align(lipgloss.Center))
	readHeadingRender = newCachedStyle(readHeading)
	readQuoteRender = newCachedStyle(readQuote)
	readCiteCentered = newCachedStyle(readCite.Align(lipgloss.Center))
	readCaptionCentered = newCachedStyle(readCaption.Align(lipgloss.Center))
	readEpigraphCentered = newCachedStyle(readEpigraph.Align(lipgloss.Center))
	readPullQuoteCentered = newCachedStyle(readPullQuote.Align(lipgloss.Center))

	highlightColors = map[string]color.Color{
		"yellow": adaptiveColor("#FBEFB5", "#5C4A18"),
		"green":  adaptiveColor("#CFEBD3", "#234A2E"),
		"blue":   adaptiveColor("#D2E4F7", "#223E5C"),
		"pink":   adaptiveColor("#F8D6E2", "#5A2B3D"),
	}
	highlightStyles = make(map[string]lipgloss.Style, len(highlightColors))
	for name, c := range highlightColors {
		highlightStyles[name] = background(lipgloss.NewStyle(), c)
	}
}

// highlightBackground returns the background colour for a highlight name.
func highlightBackground(name string) color.Color {
	if c, ok := highlightColors[name]; ok {
		return c
	}
	return highlightColors["yellow"]
}
