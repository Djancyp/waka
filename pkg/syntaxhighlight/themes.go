package syntaxhighlight

import "github.com/alecthomas/chroma/v2/styles"

// Theme represents a color theme for syntax highlighting
type Theme struct {
	Name   string
	Type   string // "dark" | "light" | "ansi"
	Style  string // chroma style name
	Dark   bool   // whether this is a dark theme
}

// Built-in themes
var BuiltinThemes = map[string]Theme{
	"dracula": {
		Name:   "Dracula",
		Type:   "dark",
		Style:  "dracula",
		Dark:   true,
	},
	"github-dark": {
		Name:   "GitHub Dark",
		Type:   "dark",
		Style:  "github-dark",
		Dark:   true,
	},
	"monokai": {
		Name:   "Monokai",
		Type:   "dark",
		Style:  "monokai",
		Dark:   true,
	},
	"onedark": {
		Name:   "One Dark",
		Type:   "dark",
		Style:  "onedark",
		Dark:   true,
	},
	"nord": {
		Name:   "Nord",
		Type:   "dark",
		Style:  "nord",
		Dark:   true,
	},
	"gruvbox": {
		Name:   "Gruvbox",
		Type:   "dark",
		Style:  "gruvbox",
		Dark:   true,
	},
	"github": {
		Name:   "GitHub Light",
		Type:   "light",
		Style:  "github",
		Dark:   false,
	},
	"light": {
		Name:   "Light",
		Type:   "light",
		Style:  "friendly",
		Dark:   false,
	},
}

// DefaultTheme is the default theme to use
const DefaultTheme = "dracula"

// GetTheme returns a theme by name, or the default theme if not found
func GetTheme(name string) Theme {
	if theme, ok := BuiltinThemes[name]; ok {
		return theme
	}
	return BuiltinThemes[DefaultTheme]
}

// GetChromaStyle returns the chroma style for a theme
func GetChromaStyle(themeName string) string {
	theme := GetTheme(themeName)
	
	// Check if the style exists in chroma
	if styles.Get(theme.Style) != nil {
		return theme.Style
	}
	
	// Fallback to dracula, then fallback
	if styles.Get("dracula") != nil {
		return "dracula"
	}
	return "fallback"
}

// GetAvailableThemes returns a list of available theme names
func GetAvailableThemes() []string {
	names := make([]string, 0, len(BuiltinThemes))
	for name := range BuiltinThemes {
		names = append(names, name)
	}
	return names
}
