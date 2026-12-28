package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// sourcePane names one top-level source screen: the local shelf, the
// PocketBook Cloud library or the OPDS catalogs.
type sourcePane int

const (
	paneLocal sourcePane = iota
	paneCloud
	paneOPDS
)

type sourcePaneDef struct {
	pane  sourcePane
	key   string
	long  string
	short string
}

var sourcePaneDefs = []sourcePaneDef{
	{pane: paneLocal, key: "1", long: "Local", short: "Local"},
	{pane: paneCloud, key: "2", long: "PocketBook Cloud", short: "Cloud"},
	{pane: paneOPDS, key: "3", long: "OPDS", short: "OPDS"},
}

// sourceSelectMsg asks the app to switch straight to one source pane.
type sourceSelectMsg struct {
	pane sourcePane
}

// sourceTabRow renders the source tabs with the active pane highlighted and an
// optional right-hand label such as a book count. It shrinks from full labels
// with number keys to short labels without numbers to fit the width. When the
// right label does not fit it is omitted, so the tabs always stay visible.
func sourceTabRow(width int, active sourcePane, right string, withKeys bool) string {
	if width <= 0 {
		return ""
	}
	right = truncate(right, max(width/2, 0))

	type layout struct {
		keys bool
		long bool
	}
	layouts := []layout{{withKeys, true}, {withKeys, false}, {false, false}}
	if !withKeys {
		layouts = []layout{{false, true}, {false, false}}
	}

	for pass := 0; pass < 2; pass++ {
		for _, lay := range layouts {
			tabs := renderSourceTabs(active, lay.keys, lay.long)
			tabsWidth := lipgloss.Width(tabs)
			if tabsWidth > width {
				continue
			}
			if pass == 0 && right != "" {
				rightWidth := lipgloss.Width(right)
				gap := width - tabsWidth - rightWidth
				if gap >= 2 {
					return tabs + strings.Repeat(" ", gap) + mutedStyle.Render(right)
				}
				continue
			}
			if pass == 1 {
				return tabs
			}
		}
	}
	return fitLine(renderSourceTabs(active, false, false), width)
}

// renderSourceTabs draws the three tabs. The active tab is bracketed and
// accented, so it stays clear without colour too.
func renderSourceTabs(active sourcePane, keys, long bool) string {
	parts := make([]string, 0, len(sourcePaneDefs))
	for _, def := range sourcePaneDefs {
		label := def.short
		if long {
			label = def.long
		}
		if keys {
			label = def.key + " " + label
		}
		if def.pane == active {
			parts = append(parts, titleStyle.Render("["+label+"]"))
		} else {
			parts = append(parts, mutedStyle.Render(label))
		}
	}
	return strings.Join(parts, "  ")
}
