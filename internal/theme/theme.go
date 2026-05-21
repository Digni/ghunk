// Package theme defines the named color themes used by the diff renderer.
package theme

import "github.com/digni/ghunk/internal/model"

// Theme holds the semantic colors for one named palette. All values are hex.
type Theme struct {
	ID   string
	Mode model.TerminalThemeMode

	Background string
	Panel      string
	Text       string

	AddedBg        string
	AddedSign      string
	AddedContentBg string

	RemovedBg        string
	RemovedSign      string
	RemovedContentBg string

	ContextBg        string
	ContextContentBg string

	LineNumberFg string
	LineNumberBg string

	Selection string

	// Syntax token colors.
	Keyword     string
	String      string
	Comment     string
	Number      string
	Function    string
	Property    string
	Type        string
	Punctuation string
}

var themes = map[string]Theme{
	"graphite": {
		ID: "graphite", Mode: model.ThemeModeDark,
		Background: "#111315", Panel: "#171a1d", Text: "#f2f4f6",
		AddedBg: "#1f3025", AddedSign: "#88d39b", AddedContentBg: "#24362a",
		RemovedBg: "#372526", RemovedSign: "#f0a0a0", RemovedContentBg: "#432b2d",
		ContextBg: "#181c20", ContextContentBg: "#1e2328",
		LineNumberFg: "#798592", LineNumberBg: "#14181b",
		Selection: "#4f5d6b",
		Keyword:   "#c792ea", String: "#a3d39c", Comment: "#6b7785", Number: "#f0a35e",
		Function: "#82aaff", Property: "#80cbc4", Type: "#ffcb6b", Punctuation: "#a6accd",
	},
	"midnight": {
		ID: "midnight", Mode: model.ThemeModeDark,
		Background: "#08111f", Panel: "#0e1b2e", Text: "#eef4ff",
		AddedBg: "#153526", AddedSign: "#69d69a", AddedContentBg: "#102a1f",
		RemovedBg: "#47262a", RemovedSign: "#ff8e8e", RemovedContentBg: "#371b1e",
		ContextBg: "#0f1b2d", ContextContentBg: "#132238",
		LineNumberFg: "#56739a", LineNumberBg: "#0b1627",
		Selection: "#2a6a8a",
		Keyword:   "#c792ea", String: "#9fe8a0", Comment: "#5a7290", Number: "#ffb86c",
		Function: "#82aaff", Property: "#8be9fd", Type: "#ffcb6b", Punctuation: "#b6c2dd",
	},
	"paper": {
		ID: "paper", Mode: model.ThemeModeLight,
		Background: "#f4efe6", Panel: "#fffaf3", Text: "#2f2417",
		AddedBg: "#dff0e1", AddedSign: "#3f8d58", AddedContentBg: "#eaf8ec",
		RemovedBg: "#f6ddde", RemovedSign: "#b4545b", RemovedContentBg: "#fbebeb",
		ContextBg: "#faf6ee", ContextContentBg: "#fffaf3",
		LineNumberFg: "#9b8367", LineNumberBg: "#f2e9dc",
		Selection: "#d2c0a5",
		Keyword:   "#a330b0", String: "#3f8d58", Comment: "#9b8367", Number: "#b3651e",
		Function: "#2b6cb0", Property: "#247c7c", Type: "#9a6b00", Punctuation: "#5b5040",
	},
	"ember": {
		ID: "ember", Mode: model.ThemeModeDark,
		Background: "#140b08", Panel: "#22120d", Text: "#fff0e6",
		AddedBg: "#183424", AddedSign: "#83d99d", AddedContentBg: "#21432c",
		RemovedBg: "#4a1f1f", RemovedSign: "#ff9d8f", RemovedContentBg: "#5a2727",
		ContextBg: "#24140e", ContextContentBg: "#2b1711",
		LineNumberFg: "#9a735f", LineNumberBg: "#1c100c",
		Selection: "#8a4d3a",
		Keyword:   "#e29bff", String: "#9be0a0", Comment: "#9a735f", Number: "#ffb86c",
		Function: "#ffae73", Property: "#ffc6a0", Type: "#ffcb6b", Punctuation: "#d8b9a8",
	},
}

// DefaultThemeName is the fallback theme.
const DefaultThemeName = "graphite"

// Get returns the named theme, or the default when name is empty/unknown.
func Get(name string) Theme {
	if t, ok := themes[name]; ok {
		return t
	}
	return themes[DefaultThemeName]
}

// Names returns the available theme names.
func Names() []string {
	return []string{"graphite", "midnight", "paper", "ember"}
}

// ForMode returns a sensible default theme for a detected terminal mode.
func ForMode(mode model.TerminalThemeMode) Theme {
	if mode == model.ThemeModeLight {
		return themes["paper"]
	}
	return themes[DefaultThemeName]
}
