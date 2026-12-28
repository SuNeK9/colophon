package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/aliefe04/colophon/internal/config"
)

type colorPair struct{ light, dark string }

// adaptiveColor chooses the variant that matches the terminal background.
func adaptiveColor(light, dark string) color.Color {
	if terminalDarkBackground {
		return lipgloss.Color(dark)
	}
	return lipgloss.Color(light)
}

func fixedColor(hex string) color.Color {
	return lipgloss.Color(hex)
}

var colorBackground color.Color = adaptiveColor("#FAF8F2", "#171A20")

func applyTheme(p config.Preferences) {
	if p.Theme == "terminal" {
		// The terminal theme uses the terminal's own foreground and only ANSI
		// palette indices for emphasis, so it matches any terminal scheme.
		colorText = nil
		colorMuted = fixedColor("8")
		colorFaint = fixedColor("8")
		colorSelection = fixedColor("8")
		colorBackground = nil
		colorSuccess = fixedColor("2")
		colorError = fixedColor("1")
		colorAccent = fixedColor("3")
		colorReadText = nil
		colorReadDim = fixedColor("8")
		applyStyles()
		return
	}
	colorText = adaptiveColor("#22201C", "#EDE7DA")
	colorMuted = adaptiveColor("#6B6459", "#A29A8B")
	colorFaint = adaptiveColor("#C3BAA8", "#4B463E")
	colorSelection = adaptiveColor("#EFE2C4", "#34302A")
	colorBackground = adaptiveColor("#FAF8F2", "#171A20")
	colorSuccess = adaptiveColor("#2D6A46", "#86C79F")
	colorError = adaptiveColor("#A3281C", "#F09A8E")
	switch p.Theme {
	case "dark":
		colorText = fixedColor("#E6E8ED")
		colorMuted = fixedColor("#A0A8B7")
		colorFaint = fixedColor("#455064")
		colorSelection = fixedColor("#29354A")
		colorBackground = fixedColor("#171A20")
	case "light":
		colorText = fixedColor("#20242A")
		colorMuted = fixedColor("#59636F")
		colorFaint = fixedColor("#C6CED8")
		colorSelection = fixedColor("#DDE8F5")
		colorBackground = fixedColor("#FAFBFD")
	case "sepia":
		colorText = fixedColor("#3B3025")
		colorMuted = fixedColor("#766452")
		colorFaint = fixedColor("#C5B79E")
		colorSelection = fixedColor("#E1D1AF")
		colorBackground = fixedColor("#F1E5CA")
	}
	accents := map[string]colorPair{
		"blue": {light: "#245BB3", dark: "#8DB5FA"}, "green": {light: "#256A45", dark: "#80C99D"}, "amber": {light: "#8A5A0B", dark: "#E2A65A"}, "purple": {light: "#7437A3", dark: "#C69BED"}, "rose": {light: "#A6385C", dark: "#EF9DB9"},
	}
	accent := accents[p.Accent]
	colorAccent = adaptiveColor(accent.light, accent.dark)
	if p.Theme == "dark" {
		colorAccent = fixedColor(accent.dark)
		colorSuccess = fixedColor("#86C79F")
		colorError = fixedColor("#F09A8E")
	} else if p.Theme != "auto" {
		colorAccent = fixedColor(accent.light)
		colorSuccess = fixedColor("#2D6A46")
		colorError = fixedColor("#A3281C")
	}
	colorReadText, colorReadDim = colorText, colorMuted
	applyStyles()
}
