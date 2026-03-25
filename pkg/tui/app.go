package tui

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/ardanlabs/kronk/sdk/kronk"
	"github.com/ardanlabs/kronk/sdk/kronk/model"
	"github.com/ardanlabs/kronk/sdk/tools/defaults"
	"github.com/ardanlabs/kronk/sdk/tools/libs"
	"github.com/ardanlabs/kronk/sdk/tools/models"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/go-enry/go-enry/v2"
	"github.com/yourorg/waka/internal/logger"
	"github.com/yourorg/waka/pkg/localai"
	"github.com/yourorg/waka/pkg/rag"
	"github.com/yourorg/waka/pkg/tui/textarea"
)

// Spinner frames for loading animation
var spinnerFrames = []string{" ⠋ ", " ⠙ ", " ⠹ ", " ⠸ ", " ⠼ ", " ⠴ ", " ⠦ ", " ⠧ ", " ⠇", " ⠏ "}

// Styles
var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(lipgloss.Color("#7D56F4"))

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#888888")).
			Italic(true)

	messageStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#1F1F1F"))

	userMessageStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#2A9D8F")).
				Bold(true).
				Background(lipgloss.Color("#1F1F1F"))

	assistantMessageStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(lipgloss.Color("#1F1F1F"))

	reasoningStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#3B3B3B")).
			Italic(true).
			Background(lipgloss.Color("#1F1F1F"))

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF0000")).
			Bold(true).
			Background(lipgloss.Color("#1F1F1F"))

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666")).
			Italic(true).
			Background(lipgloss.Color("#1F1F1F"))
)

// Message represents a chat message.
type Message struct {
	Role        string // "user", "assistant", "system", "error"
	Content     string
	IsReasoning bool
}

// Model is the main TUI model.
type Model struct {
	messages      []Message
	input         *textarea.TextArea
	viewport      viewport.Model
	quitting      bool
	width         int
	height        int
	isStreaming   bool
	localAIClient *localai.Client
	isLoading     bool
	spinnerFrame  int          // for loading spinner
	streamSpinner int          // for streaming spinner
	program       *tea.Program // set via SetProgram after tea.NewProgram
	// RAG configuration
	ragEnabled  bool
	ragIndexDir string
	ragTopK     int
	ragTopN     int
	// RAG cached models (loaded once, reused)
	ragEmbedClient  *localai.Client
	ragRerankClient *kronk.Kronk
	ragStore        *rag.VectorStore
	ragIndexer      *rag.Indexer
}

// Messages
type (
	tickMsg struct{}

	// streamTokenMsg carries a single streaming token to Update().
	streamTokenMsg struct {
		Token       string
		IsReasoning bool
	}

	// streamDoneMsg signals that streaming has finished.
	streamDoneMsg struct{}

	// streamErrMsg carries a streaming error to Update().
	streamErrMsg struct{ err error }

	// loadCompleteMsg is sent when model loading completes.
	loadCompleteMsg struct {
		client *localai.Client
		err    error
	}
)

// New creates a new TUI model.
func New() *Model {
	logger.Debug("TUI: Creating new model")

	cfg := localai.DefaultConfig()
	client, err := localai.NewClient(cfg)
	if err != nil {
		logger.Error("TUI: Could not initialize local AI client: %v", err)
		fmt.Printf("Warning: Could not initialize local AI: %v\n", err)
	} else {
		logger.Debug("TUI: Local AI client created successfully")
	}

	// Create textarea with bubbles v2
	input := textarea.New()
	input.SetPlaceholder("Type your message...")
	input.SetWidth(60)
	input.SetHeight(4)

	// Create viewport for scrollable messages
	vp := viewport.New(80, 20)

	m := &Model{
		messages:      []Message{},
		input:         &input,
		viewport:      vp,
		localAIClient: client,
		isLoading:     true,
		spinnerFrame:  0,
		streamSpinner: 0,
		// RAG configuration
		ragEnabled:  true, // Enabled for codebase-aware chat
		ragIndexDir: ".waka/index",
		ragTopK:     5, // Fast search
		ragTopN:     2, // Fast rerank
	}

	logger.Debug("TUI: Model created successfully")
	return m
}

// SetProgram stores the tea.Program so goroutines can call p.Send().
// Call this immediately after tea.NewProgram(m).
func (m *Model) SetProgram(p *tea.Program) {
	m.program = p
}

// Init initializes the model.
func (m *Model) Init() tea.Cmd {
	logger.Debug("TUI Init: Called")
	m.input.Focus()
	return loadModelCmd
}

// loadModelCmd loads the local AI model in the background.
func loadModelCmd() tea.Msg {
	logger.Debug("loadModelCmd: Starting model load")
	ctx := context.Background()

	cfg := localai.DefaultConfig()
	logger.Debug("loadModelCmd: Creating client with model spec: %+v", cfg.ModelSpec)

	client, err := localai.NewClient(cfg)
	if err != nil {
		logger.Error("loadModelCmd: Failed to create client: %v", err)
		return loadCompleteMsg{err: err}
	}

	logger.Debug("loadModelCmd: Client created, starting load")
	if err := client.LoadWithConfig(ctx, cfg); err != nil {
		logger.Error("loadModelCmd: Failed to load model: %v", err)
		return loadCompleteMsg{err: err}
	}

	logger.Debug("loadModelCmd: Model loaded successfully")
	return loadCompleteMsg{client: client}
}

// Update handles messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	logger.Debug("TUI Update: Received message type: %T", msg)

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		logger.Debug("TUI Update: KeyPressMsg: %q", msg.String())
		switch msg.String() {
		case "ctrl+c", "ctrl+d":
			m.quitting = true
			return m, tea.Quit
		case "enter":
			// Submit on enter if not multi-line (no shift or ctrl)
			if m.input.Value() != "" && !m.isStreaming && m.input.LineCount() == 1 {
				return m, m.submitMessage()
			}
		case "pgup":
			// Scroll up in messages
			m.viewport.ScrollUp(10)
			return m, nil
		case "pgdown":
			// Scroll down in messages
			m.viewport.ScrollDown(10)
			return m, nil
		case "home":
			// Scroll to top
			m.viewport.GotoTop()
			return m, nil
		case "end":
			// Scroll to bottom
			m.viewport.GotoBottom()
			return m, nil
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.SetWidth(msg.Width - 4)
		m.input.SetHeight(4) // Fixed height for textarea
		// Update viewport size (reserve space for header and input)
		viewportHeight := msg.Height - 8 // header (2) + input (4) + help (1) + spacing (1)
		if viewportHeight < 5 {
			viewportHeight = 5
		}
		m.viewport.Width = msg.Width - 4
		m.viewport.Height = viewportHeight
		// Auto-scroll to bottom on resize
		m.viewport.GotoBottom()
		// Start spinner tick if loading
		if m.isLoading {
			return m, tick()
		}
		return m, nil

	case tickMsg:
		if m.isLoading {
			// Animate spinner
			m.spinnerFrame = (m.spinnerFrame + 1) % len(spinnerFrames)
			return m, tick()
		}
		return m, nil

	case loadCompleteMsg:
		if msg.err != nil {
			m.messages = append(m.messages, Message{
				Role:    "error",
				Content: fmt.Sprintf("Failed to load model: %v", msg.err),
			})
			m.isLoading = false
		} else {
			m.localAIClient = msg.client
			m.isLoading = false
			m.messages = append(m.messages, Message{
				Role:    "system",
				Content: "",
			})
			m.input.Focus()

			// Initialize RAG cache in background
			if m.ragEnabled {
				go m.initializeRAGCache()
			}
		}
		return m, nil

	// --- Streaming messages sent via p.Send() from the goroutine ---

	case streamTokenMsg:
		logger.Debug("TUI Update: streamTokenMsg: %q (reasoning: %v)", msg.Token, msg.IsReasoning)
		if m.isStreaming && len(m.messages) > 0 {
			last := &m.messages[len(m.messages)-1]
			if last.Role == "assistant" {
				if msg.IsReasoning {
					if !strings.Contains(last.Content, "[REASONING]") {
						last.Content = "[REASONING]"
					}
					last.Content += msg.Token
				} else {
					// Close reasoning block if open.
					if strings.Contains(last.Content, "[REASONING]") &&
						!strings.Contains(last.Content, "[/REASONING]") {
						last.Content += "[/REASONING]\n\n"
					}
					last.Content += msg.Token
				}
			}
		}
		// Animate streaming spinner
		m.streamSpinner = (m.streamSpinner + 1) % len(spinnerFrames)
		// Auto-scroll to bottom when receiving tokens
		m.viewport.GotoBottom()
		return m, nil

	case streamDoneMsg:
		logger.Debug("TUI Update: streamDoneMsg")
		m.isStreaming = false
		m.streamSpinner = 0
		// Auto-scroll to bottom when streaming is done
		m.viewport.GotoBottom()
		return m, nil

	case streamErrMsg:
		logger.Error("TUI Update: streamErrMsg: %v", msg.err)
		m.isStreaming = false
		// Replace the empty placeholder with the error.
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == "assistant" {
			m.messages[len(m.messages)-1] = Message{
				Role:    "error",
				Content: fmt.Sprintf("Streaming error: %v", msg.err),
			}
		} else {
			m.messages = append(m.messages, Message{
				Role:    "error",
				Content: fmt.Sprintf("Streaming error: %v", msg.err),
			})
		}
		return m, nil
	}

	// Update textarea and capture the updated state
	updatedModel, cmd := m.input.Update(msg)
	if updatedModel != nil {
		if updatedTextArea, ok := updatedModel.(*textarea.TextArea); ok {
			m.input = updatedTextArea
		}
	}
	return m, cmd
}

// submitMessage adds the user message and kicks off the AI response.
func (m *Model) submitMessage() tea.Cmd {
	content := m.input.Value()
	logger.Debug("submitMessage: User input: %q", content)
	m.input.Clear()

	m.messages = append(m.messages, Message{
		Role:    "user",
		Content: content,
	})

	if m.isLoading {
		m.messages = append(m.messages, Message{
			Role:    "system",
			Content: "⏳ Model is still loading, please wait...",
		})
		return nil
	}

	if m.localAIClient == nil || !m.localAIClient.IsLoaded() {
		m.isStreaming = true
		return simulateResponse(content)
	}

	// Add empty assistant placeholder — the streaming goroutine will fill it.
	m.messages = append(m.messages, Message{
		Role:    "assistant",
		Content: "",
	})
	m.isStreaming = true

	// startStreamingCmd launches the goroutine and returns immediately (nil msg).
	return m.startStreamingCmd(content)
}

// startStreamingCmd returns a tea.Cmd that launches a goroutine.
// The goroutine uses p.Send() to push each token into the Update() loop.
func (m *Model) startStreamingCmd(userMessage string) tea.Cmd {
	return func() tea.Msg {
		// Require program to have been set via SetProgram.
		if m.program == nil {
			return streamErrMsg{fmt.Errorf("tea.Program not set; call SetProgram after tea.NewProgram")}
		}

		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()

			// RAG: Search codebase if enabled and cached
			var ragContext string
			if m.ragEnabled && m.ragIndexer != nil {
				ragContext = m.searchRAGCached(ctx, userMessage)
				if ragContext != "" {
					logger.Debug("RAG: Found context, injecting into prompt")
				}
			}

			// Build system prompt with RAG context if available
			systemPrompt := "You are waka, a helpful AI assistant."
			if ragContext != "" {
				systemPrompt = fmt.Sprintf(`You are waka, a helpful AI assistant with access to the user's codebase.

%s

When answering questions about code, refer to the relevant files and line numbers from the context above. If the context doesn't contain relevant information, answer based on your general knowledge.`, ragContext)
			}

			messages := []model.D{
				{"role": "system", "content": systemPrompt},
				{"role": "user", "content": userMessage},
			}

			d := model.D{
				"messages":    messages,
				"temperature": 0.7,
				"top_p":       0.9,
				"top_k":       40,
				"max_tokens":  1024,
				"stream":      true,
			}

			logger.Debug("startStreamingCmd goroutine: Calling ChatStreaming")
			ch, err := m.localAIClient.ChatStreaming(ctx, d)
			if err != nil {
				logger.Error("startStreamingCmd goroutine: ChatStreaming error: %v", err)
				m.program.Send(streamErrMsg{err})
				return
			}
			logger.Debug("startStreamingCmd goroutine: Channel open, reading tokens")

			for resp := range ch {
				if len(resp.Choices) == 0 {
					continue
				}

				choice := resp.Choices[0]

				switch choice.FinishReason() {
				case model.FinishReasonError:
					m.program.Send(streamErrMsg{fmt.Errorf("model reported finish reason: error")})
					return

				case model.FinishReasonStop:
					// Normal completion — fall through to send streamDoneMsg below.
					m.program.Send(streamDoneMsg{})
					return

				default:
					delta := choice.Delta

					if delta.Reasoning != "" {
						logger.Stream("goroutine: reasoning token: %q", delta.Reasoning)
						m.program.Send(streamTokenMsg{
							Token:       delta.Reasoning,
							IsReasoning: true,
						})
					}

					if delta.Content != "" {
						logger.Stream("goroutine: content token: %q", delta.Content)
						m.program.Send(streamTokenMsg{
							Token:       delta.Content,
							IsReasoning: false,
						})
					}
				}
			}

			// Channel closed without an explicit stop frame.
			m.program.Send(streamDoneMsg{})
		}()

		// Return nil so Update() receives no immediate message from this Cmd.
		return nil
	}
}

// View renders the UI.
func (m *Model) View() tea.View {
	if m.quitting {
		return tea.NewView("Goodbye! 👋\n")
	}

	// Render header
	header := m.renderHeader()

	// Render loading message with spinner or messages through viewport
	var messages string
	if m.isLoading {
		spinnerChar := spinnerFrames[m.spinnerFrame]
		loadingText := fmt.Sprintf("%s Loading model...", spinnerChar)
		loadingStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#888888")).
			Background(lipgloss.Color("#1F1F1F"))
		messages = loadingStyle.Render(loadingText)
	} else {
		messagesContent := m.renderMessages()
		m.viewport.SetContent(messagesContent)
		messages = m.viewport.View()
	}

	// Render input area at the bottom (only when model is loaded)
	var inputSection string
	if !m.isLoading {
		helpText := helpStyle.Width(m.width).Render("PgUp/PgDown: scroll • Ctrl+J: new line • Enter: send • Ctrl+C: quit")
		inputView := m.renderInput()
		inputSection = inputView + "\n" + helpText
	}

	// Build layout: header + viewport messages + input (fixed at bottom)
	var layout strings.Builder
	layout.WriteString(header)
	layout.WriteString("\n\n")
	layout.WriteString(messages)
	layout.WriteString("\n")
	if !m.isLoading {
		layout.WriteString(inputSection)
	}

	// Apply background color and fill the entire screen with padding
	viewContent := lipgloss.NewStyle().
		Background(lipgloss.Color("#1F1F1F")).
		Width(m.width).
		Height(m.height).
		Render(layout.String())

	view := tea.NewView(viewContent)
	view.AltScreen = true
	return view
}

func (m *Model) renderHeader() string {
	header := titleStyle.Render("waka") + subtitleStyle.Render("Local AI-powered CLI agent")
	return lipgloss.NewStyle().Background(lipgloss.Color("#1F1F1F")).Width(m.width).Render(header)
}

func (m *Model) renderMessages() string {
	var lines []string

	for _, msg := range m.messages {
		rendered := m.renderMessage(msg)
		lines = append(lines, strings.Split(rendered, "\n")...)
	}

	// Fill remaining space with empty styled lines
	for len(lines) < m.viewport.Height {
		lines = append(lines,
			lipgloss.NewStyle().
				Background(lipgloss.Color("#1F1F1F")).
				Width(m.viewport.Width).
				Render(""),
		)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderMessage(msg Message) string {
	// Get spinner character - only show for the last message during streaming
	streamSpinnerChar := ""
	isLastMessage := len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == "assistant"
	if m.isStreaming && isLastMessage && m.streamSpinner < len(spinnerFrames) {
		streamSpinnerChar = " " + spinnerFrames[m.streamSpinner]
	}

	switch msg.Role {
	case "user":
		return wrapTextWithBG(userMessageStyle, ":"+msg.Content, m.width-12)
	case "assistant":
		content := msg.Content
		if strings.Contains(content, "[REASONING]") {
			parts := strings.SplitN(content, "[/REASONING]\n\n", 2)
			if len(parts) == 2 {
				reasoning := strings.TrimPrefix(parts[0], "[REASONING]")
				thinkingLabel := streamSpinnerChar + ":\n"
				assistantLabel := streamSpinnerChar + ": "
				return wrapTextWithBG(reasoningStyle, thinkingLabel+reasoning, m.width-12) + "\n\n" +
					wrapTextWithBG(assistantMessageStyle, assistantLabel+highlightCode(parts[1]), m.width-12)
			}
		}
		assistantLabel := "Waka" + streamSpinnerChar + ": "
		return wrapTextWithBG(assistantMessageStyle, assistantLabel+highlightCode(content), m.width-12)
	case "system":
		return wrapTextWithBG(messageStyle, msg.Content, m.width-12)
	case "error":
		return wrapTextWithBG(errorStyle, "Error: "+msg.Content, m.width-12)
	default:
		return msg.Content
	}
}

// highlightCode applies syntax highlighting to code blocks and markdown
func highlightCode(text string) string {
	// First, handle code blocks with language specification
	codeBlockStart := strings.Index(text, "```")
	if codeBlockStart != -1 {
		var result strings.Builder
		remaining := text

		for {
			start := strings.Index(remaining, "```")
			if start == -1 {
				result.WriteString(remaining)
				break
			}

			// Add text before code block (with markdown highlighting)
			result.WriteString(highlightMarkdown(remaining[:start]))

			// Find end of code block
			afterStart := remaining[start+3:]
			end := strings.Index(afterStart, "```")
			if end == -1 {
				result.WriteString(remaining[start:])
				break
			}

			// Extract language and code
			codeContent := afterStart[:end]
			lines := strings.Split(codeContent, "\n")

			// First line might be language identifier
			language := ""
			codeLines := lines
			if len(lines) > 0 && !strings.Contains(lines[0], " ") && lines[0] != "" {
				language = lines[0]
				codeLines = lines[1:]
			}

			// Render code block with styling
			result.WriteString(renderCodeBlock(codeLines, language))

			// Continue after code block
			remaining = afterStart[end+3:]
		}

		return result.String()
	}

	// No code blocks, just highlight markdown
	return highlightMarkdown(text)
}

// highlightMarkdown applies markdown-style highlighting
func highlightMarkdown(text string) string {
	var result strings.Builder
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}
		result.WriteString(highlightMarkdownLine(line))
	}

	return result.String()
}

// highlightMarkdownLine highlights a single markdown line
func highlightMarkdownLine(line string) string {
	// Headers
	if strings.HasPrefix(line, "### ") {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#56B6C2")).
			Bold(true).
			Render(line)
	}
	if strings.HasPrefix(line, "## ") {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#61AFEF")).
			Bold(true).
			Render(line)
	}
	if strings.HasPrefix(line, "# ") {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#C678DD")).
			Bold(true).
			Render(line)
	}

	// List items
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#ABB2BF")).
			Render(line)
	}

	// Numbered lists
	if len(line) > 2 && line[1] == '.' && line[0] >= '0' && line[0] <= '9' {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#ABB2BF")).
			Render(line)
	}

	// Bold text (**text** or __text__)
	boldPattern := regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	line = boldPattern.ReplaceAllStringFunc(line, func(match string) string {
		content := strings.Trim(match, "*_")
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#E5C07B")).
			Bold(true).
			Render(content)
	})

	// Inline code (`code`)
	codePattern := regexp.MustCompile("`([^`]+)`")
	line = codePattern.ReplaceAllStringFunc(line, func(match string) string {
		content := strings.Trim(match, "`")
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#98C379")).
			Background(lipgloss.Color("#2D2D2D")).
			Render("`" + content + "`")
	})

	// Italic text (*text* or _text_)
	italicPattern := regexp.MustCompile(`\*([^*]+)\*|_([^_]+)_`)
	line = italicPattern.ReplaceAllStringFunc(line, func(match string) string {
		content := strings.Trim(match, "*_")
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#C678DD")).
			Italic(true).
			Render(content)
	})

	return lipgloss.NewStyle().Render(line)
}

// Code block syntax highlighting colors
const (
	codeBgColor = "#2D2D2D"
	borderColor = "#7D56F4"
)

// highlightCodeBlock uses chroma for proper syntax highlighting
func highlightCodeBlock(code, language string) string {
	// Detect language if not specified
	if language == "" || language == "text" {
		language = detectLanguageFromCode(code)
	}

	// Use chroma's quick highlight for terminal output
	var buf bytes.Buffer
	err := quick.Highlight(&buf, code, language, "terminal256", "dracula")
	if err != nil {
		// Fallback to plain text
		return code
	}

	return buf.String()
}

// detectLanguageFromCode detects the programming language from code
func detectLanguageFromCode(code string) string {
	if code == "" {
		return "text"
	}
	language := enry.GetLanguage("", []byte(code))
	if language == enry.OtherLanguage {
		return "text"
	}
	return strings.ToLower(language)
}

// renderCodeBlock renders a code block with syntax highlighting
func renderCodeBlock(lines []string, language string) string {
	// Join lines for highlighting
	code := strings.Join(lines, "\n")

	// Highlight using chroma
	highlighted := highlightCodeBlock(code, language)

	var b strings.Builder

	// Top border with language
	headerStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder(), true, false, false, false).
		BorderForeground(lipgloss.Color(borderColor)).
		Background(lipgloss.Color(codeBgColor)).
		Foreground(lipgloss.Color("#888888"))
	b.WriteString(headerStyle.Render(" " + language + " "))
	b.WriteString("\n")

	// Code content (already highlighted with ANSI codes)
	b.WriteString(lipgloss.NewStyle().
		Background(lipgloss.Color(codeBgColor)).
		Render(highlighted))
	b.WriteString("\n")

	// Bottom border
	footerStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder(), false, false, true, false).
		BorderForeground(lipgloss.Color(borderColor)).
		Background(lipgloss.Color(codeBgColor))
	b.WriteString(footerStyle.Render(""))

	return b.String()
}

// highlightCodeLine is deprecated - using highlightCodeBlock instead
func highlightCodeLine(line, language string) string {
	return line
}

// wrapTextWithBG wraps text and applies background to full width
func wrapTextWithBG(style lipgloss.Style, text string, maxWidth int) string {
	if maxWidth <= 0 {
		return style.Render(text)
	}

	// Split text into lines
	lines := strings.Split(text, "\n")
	var wrappedLines []string

	for _, line := range lines {
		// Word wrap each line
		words := strings.Fields(line)
		if len(words) == 0 {
			wrappedLines = append(wrappedLines, "")
			continue
		}

		var currentLine string
		for _, word := range words {
			testLine := currentLine
			if testLine == "" {
				testLine = word
			} else {
				testLine = currentLine + " " + word
			}

			if len(testLine) > maxWidth {
				if currentLine != "" {
					wrappedLines = append(wrappedLines, style.Width(maxWidth).Render(currentLine))
				}
				currentLine = word
			} else {
				currentLine = testLine
			}
		}

		if currentLine != "" {
			wrappedLines = append(wrappedLines, style.Width(maxWidth).Render(currentLine))
		}
	}

	return strings.Join(wrappedLines, "\n")
}

// wrapText wraps text to fit within max width
func wrapText(text string, maxWidth int) string {
	if maxWidth <= 0 {
		return text
	}
	// Simple word wrapping
	words := strings.Fields(text)
	if len(words) == 0 {
		return text
	}

	var lines []string
	var currentLine string

	for _, word := range words {
		testLine := currentLine
		if testLine == "" {
			testLine = word
		} else {
			testLine = currentLine + " " + word
		}

		if len(testLine) > maxWidth {
			if currentLine != "" {
				lines = append(lines, currentLine)
			}
			currentLine = word
		} else {
			currentLine = testLine
		}
	}

	if currentLine != "" {
		lines = append(lines, currentLine)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderInput() string {
	maxWidth := m.width - 4
	if maxWidth < 20 {
		maxWidth = 20
	}

	m.input.SetWidth(maxWidth)

	inputView := m.input.ViewString()

	// Wrap with full-width background
	return lipgloss.NewStyle().
		Background(lipgloss.Color("#1F1F1F")).
		Width(m.width).
		Render(inputView)
}

// GetClient returns the local AI client.
func (m *Model) GetClient() *localai.Client {
	return m.localAIClient
}

// loadEmbeddingModel loads an embedding model
func loadEmbeddingModel(ctx context.Context, modelURL string) (*localai.Client, error) {
	cfg := localai.Config{
		ModelSpec: localai.ModelSpec{
			SourceURL: modelURL,
		},
	}

	client, err := localai.NewClient(cfg)
	if err != nil {
		return nil, err
	}

	if err := client.LoadWithConfig(ctx, cfg); err != nil {
		return nil, err
	}

	return client, nil
}

// loadRerankModel loads a rerank model
func loadRerankModel(ctx context.Context, modelURL string) (*kronk.Kronk, error) {
	if modelURL == "" {
		return nil, nil
	}

	// Download libraries
	libsInstance, err := libs.New(libs.WithVersion(defaults.LibVersion("")))
	if err != nil {
		return nil, err
	}

	silentLogger := func(ctx context.Context, msg string, args ...any) {}
	if _, err := libsInstance.Download(ctx, silentLogger); err != nil {
		return nil, fmt.Errorf("unable to install llama.cpp: %w", err)
	}

	// Download model
	mdls, err := models.New()
	if err != nil {
		return nil, err
	}

	mp, err := mdls.Download(ctx, silentLogger, modelURL, "")
	if err != nil {
		return nil, fmt.Errorf("unable to download rerank model: %w", err)
	}

	// Initialize kronk
	if err := kronk.Init(kronk.WithLogLevel(kronk.LogSilent)); err != nil {
		return nil, err
	}

	cfg := model.Config{
		ModelFiles: mp.ModelFiles,
	}

	krn, err := kronk.New(cfg)
	if err != nil {
		return nil, fmt.Errorf("unable to create rerank model: %w", err)
	}

	return krn, nil
}

// initializeRAGCache loads RAG models once for reuse
func (m *Model) initializeRAGCache() {
	ctx := context.Background()
	modelSpecs := rag.DefaultModelSpecs()

	logger.Debug("RAG: Initializing cache...")

	// Load vector store
	store, err := rag.NewVectorStore(m.ragIndexDir)
	if err != nil {
		logger.Debug("RAG: No index found, skipping cache init")
		return
	}
	if store.Count() == 0 {
		logger.Debug("RAG: Index empty, skipping cache init")
		return
	}
	m.ragStore = store

	// Load embedding model
	embedClient, err := loadEmbeddingModel(ctx, modelSpecs.EmbeddingModel)
	if err != nil {
		logger.Error("RAG: Failed to load embedding model: %v", err)
		return
	}
	m.ragEmbedClient = embedClient

	// Create embedder and indexer
	embedder, err := rag.NewEmbedder(embedClient)
	if err != nil {
		return
	}

	indexer, err := rag.NewIndexer(store, embedder, rag.IndexerConfig{
		RootDir:    ".",
		ModelSpecs: modelSpecs,
	})
	if err != nil {
		return
	}
	m.ragIndexer = indexer

	// Load rerank model
	rerankClient, err := loadRerankModel(ctx, modelSpecs.RerankModel)
	if err != nil {
		logger.Error("RAG: Failed to load rerank model: %v", err)
		return
	}
	m.ragRerankClient = rerankClient
	indexer.SetRerankClient(rerankClient)

	logger.Debug("RAG: Cache initialized successfully")
}

// searchRAGCached searches using cached RAG models (fast)
func (m *Model) searchRAGCached(ctx context.Context, query string) string {
	if !m.ragEnabled || m.ragIndexer == nil {
		return ""
	}

	embedCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	context, err := m.ragIndexer.SearchQuery(embedCtx, query, m.ragTopK, m.ragTopN)
	if err != nil {
		logger.Error("RAG: Search failed: %v", err)
		return ""
	}

	return context
}

func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg {
		return tickMsg{}
	})
}

func simulateResponse(userMessage string) tea.Cmd {
	return func() tea.Msg {
		time.Sleep(500 * time.Millisecond)
		return Message{
			Role:    "assistant",
			Content: fmt.Sprintf("You said: %s\n\n[Local AI response - model not loaded]", userMessage),
		}
	}
}
