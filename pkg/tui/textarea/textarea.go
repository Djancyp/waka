package textarea

import (
	"fmt"
	"strings"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/viewport"
)

// TextArea is a multi-line text input component
type TextArea struct {
	lines       []string
	cursorRow   int
	cursorCol   int
	width       int
	height      int
	focus       bool
	placeholder string
	viewport    viewport.Model
	cursor      cursor.Model
	style       Style
}

// Style holds styling for the textarea
type Style struct {
	Base         lipgloss.Style
	Cursor       lipgloss.Style
	Placeholder  lipgloss.Style
	LineNumber   lipgloss.Style
	Border       lipgloss.Style
}

// DefaultStyle returns the default style
func DefaultStyle() Style {
	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Background(lipgloss.Color("#1F1F1F"))

	lineNumber := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00FF8D")).
		Background(lipgloss.Color("#1F1F1F")).
		Width(3).
		Align(lipgloss.Right)

	return Style{
		Base:        lipgloss.NewStyle().Background(lipgloss.Color("#1F1F1F")),
		Cursor:      lipgloss.NewStyle().Foreground(lipgloss.Color("#FF007F")).Bold(true).Background(lipgloss.Color("#1F1F1F")),
		Placeholder: lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Background(lipgloss.Color("#1F1F1F")),
		Border:      border,
		LineNumber:  lineNumber,
	}
}

// New creates a new textarea
func New() TextArea {
	vp := viewport.New(80, 4)

	c := cursor.New()
	c.Blink = true

	return TextArea{
		lines:       []string{""},
		cursorRow:   0,
		cursorCol:   0,
		width:       80,
		height:      4,
		focus:       true,
		placeholder: "Type your message...",
		viewport:    vp,
		cursor:      c,
		style:       DefaultStyle(),
	}
}

// SetValue sets the textarea value
func (t *TextArea) SetValue(value string) {
	if value == "" {
		t.lines = []string{""}
	} else {
		t.lines = strings.Split(value, "\n")
	}
	t.cursorRow = 0
	t.cursorCol = 0
	t.updateViewport()
}

// Value returns the current value
func (t *TextArea) Value() string {
	return strings.Join(t.lines, "\n")
}

// Clear clears the textarea
func (t *TextArea) Clear() {
	t.lines = []string{""}
	t.cursorRow = 0
	t.cursorCol = 0
	t.updateViewport()
}

// Focus focuses the textarea
func (t *TextArea) Focus() tea.Cmd {
	t.focus = true
	return nil
}

// Blur blurs the textarea
func (t *TextArea) Blur() {
	t.focus = false
	t.cursor.Blur()
}

// Focused returns whether the textarea is focused
func (t *TextArea) Focused() bool {
	return t.focus
}

// SetWidth sets the width
func (t *TextArea) SetWidth(w int) {
	t.width = w
	t.viewport.Width = w
	t.updateViewport()
}

// SetHeight sets the height
func (t *TextArea) SetHeight(h int) {
	t.height = h
	t.viewport.Height = h
	t.updateViewport()
}

// SetPlaceholder sets the placeholder text
func (t *TextArea) SetPlaceholder(p string) {
	t.placeholder = p
}

// SetStyle sets the style
func (t *TextArea) SetStyle(s Style) {
	t.style = s
}

// updateViewport updates the viewport content
func (t *TextArea) updateViewport() {
	content := t.renderLines()
	t.viewport.SetContent(content)
	t.ensureCursorVisible()
}

// renderLines renders all lines with cursor and line numbers
func (t *TextArea) renderLines() string {
	var b strings.Builder

	for i, line := range t.lines {
		if i > 0 {
			b.WriteString("\n")
		}

		// Add line number with background
		lineNumStyle := t.style.LineNumber
		lineNum := lineNumStyle.Render(fmt.Sprintf("%2d", i+1))
		b.WriteString(lineNum)
		b.WriteString(" ")

		// Render line with cursor and full width background
		rendered := t.renderLine(line, i)
		b.WriteString(rendered)
	}

	// If empty and has placeholder
	if len(t.lines) == 1 && t.lines[0] == "" && t.placeholder != "" {
		lineNumStyle := t.style.LineNumber
		lineNum := lineNumStyle.Render(" 1")
		b.WriteString(lineNum)
		b.WriteString(" ")
		placeholderStyle := t.style.Placeholder
		b.WriteString(placeholderStyle.Render(t.placeholder))
	}

	return b.String()
}

// renderLine renders a single line with cursor
func (t *TextArea) renderLine(line string, rowNum int) string {
	// Fill entire line width with background
	return t.style.Base.Width(t.viewport.Width).Render(line)
}

// ensureCursorVisible ensures the cursor is visible in the viewport
func (t *TextArea) ensureCursorVisible() {
	targetY := t.cursorRow
	if targetY < t.viewport.YOffset {
		t.viewport.SetYOffset(targetY)
	} else if targetY >= t.viewport.YOffset+t.viewport.Height {
		t.viewport.SetYOffset(targetY - t.viewport.Height + 1)
	}
}

// insertChar inserts a character at cursor position
func (t *TextArea) insertChar(char rune) {
	line := t.lines[t.cursorRow]
	left := ""
	right := line
	if t.cursorCol > 0 && t.cursorCol <= len(line) {
		left = line[:t.cursorCol]
		right = line[t.cursorCol:]
	}
	t.lines[t.cursorRow] = left + string(char) + right
	t.cursorCol++
	t.updateViewport()
}

// newLine creates a new line at cursor position
func (t *TextArea) newLine() {
	line := t.lines[t.cursorRow]
	left := ""
	right := line
	if t.cursorCol > 0 && t.cursorCol <= len(line) {
		left = line[:t.cursorCol]
		right = line[t.cursorCol:]
	}
	t.lines[t.cursorRow] = left
	newLines := make([]string, 0, len(t.lines)+1)
	newLines = append(newLines, t.lines[:t.cursorRow+1]...)
	newLines = append(newLines, right)
	newLines = append(newLines, t.lines[t.cursorRow+1:]...)
	t.lines = newLines
	t.cursorRow++
	t.cursorCol = 0
	t.updateViewport()
}

// deleteChar deletes character at cursor
func (t *TextArea) deleteChar() {
	if t.cursorRow >= len(t.lines) {
		return
	}
	line := t.lines[t.cursorRow]
	if t.cursorCol < len(line) {
		t.lines[t.cursorRow] = line[:t.cursorCol] + line[t.cursorCol+1:]
		t.updateViewport()
	} else if t.cursorRow < len(t.lines)-1 {
		nextLine := t.lines[t.cursorRow+1]
		t.lines[t.cursorRow] = line + nextLine
		t.lines = append(t.lines[:t.cursorRow+1], t.lines[t.cursorRow+2:]...)
		t.updateViewport()
	}
}

// backspace deletes character before cursor
func (t *TextArea) backspace() {
	if t.cursorRow >= len(t.lines) {
		return
	}
	if t.cursorCol > 0 {
		line := t.lines[t.cursorRow]
		t.lines[t.cursorRow] = line[:t.cursorCol-1] + line[t.cursorCol:]
		t.cursorCol--
		t.updateViewport()
	} else if t.cursorRow > 0 {
		prevLine := t.lines[t.cursorRow-1]
		currLine := t.lines[t.cursorRow]
		t.lines[t.cursorRow-1] = prevLine + currLine
		t.lines = append(t.lines[:t.cursorRow], t.lines[t.cursorRow+1:]...)
		t.cursorRow--
		t.cursorCol = len(prevLine)
		t.updateViewport()
	}
}

// moveUp moves cursor up
func (t *TextArea) moveUp() {
	if t.cursorRow > 0 {
		t.cursorRow--
		if t.cursorCol > len(t.lines[t.cursorRow]) {
			t.cursorCol = len(t.lines[t.cursorRow])
		}
		t.updateViewport()
	}
}

// moveDown moves cursor down
func (t *TextArea) moveDown() {
	if t.cursorRow < len(t.lines)-1 {
		t.cursorRow++
		if t.cursorCol > len(t.lines[t.cursorRow]) {
			t.cursorCol = len(t.lines[t.cursorRow])
		}
		t.updateViewport()
	}
}

// moveLeft moves cursor left
func (t *TextArea) moveLeft() {
	if t.cursorCol > 0 {
		t.cursorCol--
		t.updateViewport()
	} else if t.cursorRow > 0 {
		t.cursorRow--
		t.cursorCol = len(t.lines[t.cursorRow])
		t.updateViewport()
	}
}

// moveRight moves cursor right
func (t *TextArea) moveRight() {
	line := t.lines[t.cursorRow]
	if t.cursorCol < len(line) {
		t.cursorCol++
		t.updateViewport()
	} else if t.cursorRow < len(t.lines)-1 {
		t.cursorRow++
		t.cursorCol = 0
		t.updateViewport()
	}
}

// Init initializes the textarea
func (t *TextArea) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (t *TextArea) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !t.focus {
		return t, nil
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+j":
			t.newLine()
			return t, nil
		case "up", "ctrl+p":
			t.moveUp()
			return t, nil
		case "down", "ctrl+n":
			t.moveDown()
			return t, nil
		case "left":
			t.moveLeft()
			return t, nil
		case "right":
			t.moveRight()
			return t, nil
		case "delete", "ctrl+d":
			t.deleteChar()
			return t, nil
		case "backspace", "ctrl+h":
			t.backspace()
			return t, nil
		case "enter":
			return t, nil
		case "esc":
			t.Clear()
			return t, nil
		case "tab":
			for i := 0; i < 4; i++ {
				t.insertChar(' ')
			}
			return t, nil
		default:
			if msg.Text != "" {
				for _, r := range msg.Text {
					t.insertChar(r)
				}
				return t, nil
			}
		}
	case tea.WindowSizeMsg:
		if t.width == 0 {
			t.width = msg.Width
			t.viewport.Width = msg.Width
		}
		if t.height == 0 {
			t.height = 4
			t.viewport.Height = t.height
		}
		t.updateViewport()
	}

	t.cursor.Update(msg)
	return t, nil
}

// View renders the textarea
func (t *TextArea) View() tea.View {
	if !t.focus && t.Value() == "" {
		return tea.NewView(t.style.Placeholder.Render(t.placeholder))
	}
	t.updateViewport()
	content := t.viewport.View()
	return tea.NewView(t.style.Border.Render(content))
}

// ViewString renders the textarea as a string
func (t *TextArea) ViewString() string {
	if !t.focus && t.Value() == "" {
		return t.style.Placeholder.Render(t.placeholder)
	}
	t.updateViewport()
	content := t.viewport.View()
	return t.style.Border.Render(content)
}

// LineCount returns the number of lines
func (t *TextArea) LineCount() int {
	return len(t.lines)
}

// CursorPosition returns the cursor position
func (t *TextArea) CursorPosition() (row, col int) {
	return t.cursorRow, t.cursorCol
}
