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
	LineNumber   lipgloss.Style // Not used but available
	Border       lipgloss.Style
}

// DefaultStyle returns the default style
func DefaultStyle() Style {
	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62"))

	lineNumber := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241")).
		Width(3).
		Align(lipgloss.Right)

	return Style{
		Base:        lipgloss.NewStyle(),
		Cursor:      lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Bold(true),
		Placeholder: lipgloss.NewStyle().Foreground(lipgloss.Color("241")),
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
	// Subtract 4 chars for line numbers (2 digits + space + padding)
	t.width = w
	t.viewport.Width = w - 4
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

		// Add line number
		lineNum := t.style.LineNumber.Render(fmt.Sprintf("%2d", i+1))
		b.WriteString(lineNum)
		b.WriteString(" ")

		// Render line with cursor
		rendered := t.renderLine(line, i)
		b.WriteString(rendered)
	}

	// If empty and has placeholder
	if len(t.lines) == 1 && t.lines[0] == "" && t.placeholder != "" {
		lineNum := t.style.LineNumber.Render(" 1")
		b.WriteString(lineNum)
		b.WriteString(" ")
		b.WriteString(t.style.Placeholder.Render(t.placeholder))
	}

	return b.String()
}

// renderLine renders a single line with cursor
func (t *TextArea) renderLine(line string, rowNum int) string {
	// Handle cursor position
	if rowNum == t.cursorRow {
		// Split line at cursor
		left := ""
		right := line
		if t.cursorCol > 0 && t.cursorCol <= len(line) {
			left = line[:t.cursorCol]
			right = line[t.cursorCol:]
		} else if t.cursorCol == 0 {
			// Cursor at beginning
			return t.cursor.View() + t.style.Base.Render(right)
		} else {
			// Cursor at end
			return t.style.Base.Render(line) + t.cursor.View()
		}

		return t.style.Base.Render(left) + t.cursor.View() + t.style.Base.Render(right)
	}

	return t.style.Base.Render(line)
}

// ensureCursorVisible ensures the cursor is visible in the viewport
func (t *TextArea) ensureCursorVisible() {
	// Calculate cursor Y position
	targetY := t.cursorRow

	// Scroll viewport if needed
	if targetY < t.viewport.YOffset {
		t.viewport.SetYOffset(targetY)
	} else if targetY >= t.viewport.YOffset+t.viewport.Height {
		t.viewport.SetYOffset(targetY - t.viewport.Height + 1)
	}
}

// insertChar inserts a character at cursor position
func (t *TextArea) insertChar(char rune) {
	line := t.lines[t.cursorRow]

	// Insert character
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

	// Split line at cursor
	left := ""
	right := line
	if t.cursorCol > 0 && t.cursorCol <= len(line) {
		left = line[:t.cursorCol]
		right = line[t.cursorCol:]
	}

	// Replace current line with left part
	t.lines[t.cursorRow] = left

	// Insert new line with right part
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
		// Delete character to the right
		t.lines[t.cursorRow] = line[:t.cursorCol] + line[t.cursorCol+1:]
		t.updateViewport()
	} else if t.cursorRow < len(t.lines)-1 {
		// Merge with next line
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
		// Delete character to the left
		line := t.lines[t.cursorRow]
		t.lines[t.cursorRow] = line[:t.cursorCol-1] + line[t.cursorCol:]
		t.cursorCol--
		t.updateViewport()
	} else if t.cursorRow > 0 {
		// Merge with previous line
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
		// Adjust column if line is shorter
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
		// Adjust column if line is shorter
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
		// Move to end of previous line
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
		// Move to beginning of next line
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
		// Handle special keys first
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
			// Don't handle enter here - let the app decide
			return t, nil

		case "esc":
			// Clear input on escape
			t.Clear()
			return t, nil

		case "tab":
			// Insert tab as spaces
			for i := 0; i < 4; i++ {
				t.insertChar(' ')
			}
			return t, nil

		default:
			// Handle text input - check if there's text in the key press
			if msg.Text != "" {
				for _, r := range msg.Text {
					t.insertChar(r)
				}
				return t, nil
			}
		}
		// All other keys fall through

	case tea.WindowSizeMsg:
		// Adjust to window size if needed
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

	// Update cursor (bubbles v1 still uses old Cmd type, so we ignore it)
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

// LineCount returns the number of lines
func (t *TextArea) LineCount() int {
	return len(t.lines)
}

// CursorPosition returns the cursor position
func (t *TextArea) CursorPosition() (row, col int) {
	return t.cursorRow, t.cursorCol
}
