package markdown

import (
	"github.com/charmbracelet/glamour"
)

// Renderer provides markdown rendering with syntax highlighting support
type Renderer struct {
	renderer *glamour.TermRenderer
}

// RendererConfig holds configuration for the markdown renderer
type RendererConfig struct {
	Theme        string
	WordWrap     int
	Emoji        bool
	Links        bool
	CodeBlockLang bool
}

// DefaultConfig returns the default renderer configuration
func DefaultConfig() RendererConfig {
	return RendererConfig{
		Theme:        "dark",
		WordWrap:     80,
		Emoji:        true,
		Links:        true,
		CodeBlockLang: true,
	}
}

// NewRenderer creates a new markdown renderer
func NewRenderer(config RendererConfig) (*Renderer, error) {
	var style glamour.TermRendererOption

	// Use built-in glamour styles
	switch config.Theme {
	case "dark":
		style = glamour.WithDarkStyle()
	case "light":
		style = glamour.WithLightStyle()
	case "ascii":
		style = glamour.WithASCIIStyle()
	case "notty":
		style = glamour.WithNoTTY()
	default:
		style = glamour.WithDarkStyle()
	}

	options := []glamour.TermRendererOption{style}

	if config.WordWrap > 0 {
		options = append(options, glamour.WithWordWrap(config.WordWrap))
	}

	if !config.Emoji {
		options = append(options, glamour.WithEmoji(false))
	}

	if !config.Links {
		options = append(options, glamour.WithPreservedNewLines())
	}

	renderer, err := glamour.NewTermRenderer(options...)
	if err != nil {
		return nil, err
	}

	return &Renderer{
		renderer: renderer,
	}, nil
}

// Render renders markdown to styled terminal output
func (r *Renderer) Render(markdown string) (string, error) {
	if markdown == "" {
		return "", nil
	}

	return r.renderer.Render(markdown)
}

// RenderWithMaxWidth renders markdown with a specific max width
func (r *Renderer) RenderWithMaxWidth(markdown string, maxWidth int) (string, error) {
	if markdown == "" {
		return "", nil
	}

	// Create a temporary renderer with the specified width
	tempRenderer, err := glamour.NewTermRenderer(
		glamour.WithDarkStyle(),
		glamour.WithWordWrap(maxWidth),
	)
	if err != nil {
		return r.Render(markdown)
	}

	return tempRenderer.Render(markdown)
}

// Close cleans up the renderer resources
func (r *Renderer) Close() error {
	if r.renderer != nil {
		return r.renderer.Close()
	}
	return nil
}
