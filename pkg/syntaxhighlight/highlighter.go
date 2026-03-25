package syntaxhighlight

import (
	"fmt"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/alecthomas/chroma/v2/styles"
)

// Highlighter provides syntax highlighting using Chroma
type Highlighter struct {
	style *chroma.Style
}

// NewHighlighter creates a new highlighter with the specified theme
func NewHighlighter(theme string) (*Highlighter, error) {
	style := styles.Get(theme)
	if style == nil {
		style = styles.Fallback
	}
	return &Highlighter{style: style}, nil
}

// Highlight syntax highlights code for the given language
func (h *Highlighter) Highlight(code, language, format string) (string, error) {
	if code == "" {
		return "", nil
	}

	// Use chroma's quick highlight for terminal output
	var highlighted string
	var err error

	if language == "" || language == "auto" {
		// Auto-detect language
		highlighted, err = quick.Highlight(code, "", format, h.style.Name)
	} else {
		highlighted, err = quick.Highlight(code, language, format, h.style.Name)
	}

	if err != nil {
		return "", fmt.Errorf("highlighting failed: %w", err)
	}

	return highlighted, nil
}

// GetAvailableStyles returns a list of available chroma styles
func GetAvailableStyles() []string {
	return styles.Names()
}

// TerminalFormatter formats highlighted code for terminal output
func TerminalFormatter(code string, language string, theme string) (string, error) {
	style := styles.Get(theme)
	if style == nil {
		style = styles.Get("dracula")
		if style == nil {
			style = styles.Fallback
		}
	}

	// Convert code to terminal-friendly format with ANSI codes
	var sb strings.Builder
	
	// Simple approach: use chroma's HTML formatter then convert to ANSI
	// For now, we'll use a simpler approach with direct chroma lexing
	lexer := chroma.Coalesce(chroma.Lexer(chroma.StandardLexers[language]))
	if lexer == nil {
		lexer = chroma.Coalesce(chroma.Lexer(chroma.Analyse(code)))
	}
	if lexer == nil {
		return code, nil // Return plain code if no lexer found
	}

	tokens, err := lexer.Tokenise(nil, code)
	if err != nil {
		return code, nil
	}

	// Format tokens with ANSI colors
	formatter := chroma.Formatter(chroma.Terminal256Formatter)
	if formatter == nil {
		return code, nil
	}

	err = formatter.Format(&sb, style, tokens)
	if err != nil {
		return code, nil
	}

	return sb.String(), nil
}
