package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ardanlabs/kronk/sdk/kronk"
	"github.com/ardanlabs/kronk/sdk/kronk/model"
	"github.com/ardanlabs/kronk/sdk/tools/defaults"
	"github.com/ardanlabs/kronk/sdk/tools/libs"
	"github.com/ardanlabs/kronk/sdk/tools/models"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/yourorg/waka/internal/logger"
	"github.com/yourorg/waka/pkg/localai"
	"github.com/yourorg/waka/pkg/rag"
	"github.com/yourorg/waka/pkg/tui/textarea"
)

// Styles
var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(lipgloss.Color("#7D56F4")).
			Padding(0, 1).
			MarginRight(1)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#888888")).
			Italic(true)

	messageStyle = lipgloss.NewStyle().
			Padding(1, 0)

	userMessageStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#2A9D8F")).
				Bold(true)

	assistantMessageStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFFFFF"))

	reasoningStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#3B3B3B")).
			Italic(true)

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF0000")).
			Bold(true)

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666")).
			Italic(true)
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
	inputStyle := textarea.Style{
		Base:        lipgloss.NewStyle().Background(lipgloss.Color("#1F1F1F")),
		Cursor:      lipgloss.NewStyle().Foreground(lipgloss.Color("#2A9D8F")).Bold(true),
		Placeholder: lipgloss.NewStyle().Foreground(lipgloss.Color("#3B3B3B")),
		Border:      lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#3B3B3B")),
	}
	// Create textarea
	input := textarea.New()
	input.SetPlaceholder("Type your message...")
	input.SetWidth(60)
	input.SetHeight(4)
	input.SetStyle(inputStyle)
	input.Focus()

	// Create viewport for scrollable messages
	vp := viewport.New(80, 20)

	m := &Model{
		messages: []Message{
			{
				Role:    "system",
				Content: "🦅 Welcome to waka! Your local AI-powered CLI agent.\n⏳ Loading model...",
			},
		},
		input:         &input,
		viewport:      vp,
		localAIClient: client,
		isLoading:     true,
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
		return m, nil

	case tickMsg:
		return m, tick()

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
				Content: "✓ Model loaded! Ready to chat.",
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
		// Auto-scroll to bottom when receiving tokens
		m.viewport.GotoBottom()
		return m, nil

	case streamDoneMsg:
		logger.Debug("TUI Update: streamDoneMsg")
		m.isStreaming = false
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
	if updatedModel, _ := m.input.Update(msg); updatedModel != nil {
		if updatedTextArea, ok := updatedModel.(*textarea.TextArea); ok {
			m.input = updatedTextArea
		}
	}
	return m, nil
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

	// Render messages through viewport (scrollable area)
	messagesContent := m.renderMessages()
	m.viewport.SetContent(messagesContent)
	messages := m.viewport.View()

	// Render input area at the bottom (only when model is loaded)
	var inputSection string
	if !m.isLoading {
		inputSection = m.renderInput() + "\n" + helpStyle.Render("PgUp/PgDown: scroll • Ctrl+J: new line • Enter: send • Ctrl+C: quit")
	}

	// Build layout: header + viewport messages + input (fixed at bottom)
	var layout strings.Builder
	layout.WriteString(header)
	layout.WriteString("\n")
	layout.WriteString(messages)
	layout.WriteString("\n")
	if !m.isLoading {
		layout.WriteString(inputSection)
	}

	// Apply background color and fill the entire screen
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
	return titleStyle.Render("🦅 waka") + subtitleStyle.Render("Local AI-powered CLI agent")
}

func (m *Model) renderMessages() string {
	var b strings.Builder
	for _, msg := range m.messages {
		b.WriteString(m.renderMessage(msg))
		b.WriteString("\n")
	}
	return b.String()
}

func (m *Model) renderMessage(msg Message) string {
	switch msg.Role {
	case "user":
		return wrapText(userMessageStyle.Render("You: "+msg.Content), m.width-4)
	case "assistant":
		content := msg.Content
		if strings.Contains(content, "[REASONING]") {
			parts := strings.SplitN(content, "[/REASONING]\n\n", 2)
			if len(parts) == 2 {
				reasoning := strings.TrimPrefix(parts[0], "[REASONING]")
				return wrapText(reasoningStyle.Render("🤔 Thinking:\n"+reasoning), m.width-4) + "\n\n" +
					wrapText(assistantMessageStyle.Render("Waka: "+parts[1]), m.width-4)
			}
		}
		return wrapText(assistantMessageStyle.Render("Waka: "+content), m.width-4)
	case "system":
		return wrapText(messageStyle.Render(msg.Content), m.width-4)
	case "error":
		return wrapText(errorStyle.Render("Error: "+msg.Content), m.width-4)
	default:
		return msg.Content
	}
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
	// Constrain textarea width to prevent overflow
	maxWidth := m.width - 4
	if maxWidth < 20 {
		maxWidth = 20
	}
	m.input.SetWidth(maxWidth)

	inputView := m.input.View()
	return inputView.Content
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
