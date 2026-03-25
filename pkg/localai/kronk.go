package localai

import (
	"context"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/ardanlabs/kronk/sdk/kronk"
	"github.com/ardanlabs/kronk/sdk/kronk/model"
	"github.com/ardanlabs/kronk/sdk/tools/catalog"
	"github.com/ardanlabs/kronk/sdk/tools/defaults"
	"github.com/ardanlabs/kronk/sdk/tools/libs"
	"github.com/ardanlabs/kronk/sdk/tools/models"
	"github.com/yourorg/waka/internal/logger"
)

// ModelSpec defines how to obtain the model to download.
// Set either SourceURL or ModelID, not both.
type ModelSpec struct {
	SourceURL string
	ModelID   string
}

// DefaultModelSpec returns the default model configuration.
func DefaultModelSpec() ModelSpec {
	return ModelSpec{
		SourceURL: "https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q8_0.gguf",
		// ModelID: "Qwen3-0.6B-Q8_0", // Alternative: use catalog
	}
}

// Config holds configuration for the local AI client
type Config struct {
	ModelSpec     ModelSpec
	ProjURL       string
	ContextWindow int
	GPULayers     int
}

// DefaultConfig returns a default configuration
func DefaultConfig() Config {
	return Config{
		ModelSpec:     DefaultModelSpec(),
		ContextWindow: 4096,
		GPULayers:     0, // CPU only by default
	}
}

// Client wraps kronk for local AI inference
type Client struct {
	kronk     *kronk.Kronk
	modelPath models.Path
	isLoaded  bool
	modelName string
}

// NewClient creates a new local AI client
func NewClient(cfg Config) (*Client, error) {
	client := &Client{
		modelName: "local",
		isLoaded:  false,
	}

	return client, nil
}

// suppressFD redirects OS-level fd 1 (stdout) and fd 2 (stderr) to /dev/null.
// This silences C-level output from llama.cpp shared libraries that bypass
// Go's os.Stdout pointer entirely.
// Returns saved copies of the original fds so they can be restored.
func suppressFD() (savedStdout int, savedStderr int, err error) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		return 0, 0, fmt.Errorf("suppressFD: open /dev/null: %w", err)
	}
	defer null.Close()

	savedStdout, err = syscall.Dup(1)
	if err != nil {
		return 0, 0, fmt.Errorf("suppressFD: dup stdout: %w", err)
	}

	savedStderr, err = syscall.Dup(2)
	if err != nil {
		syscall.Close(savedStdout)
		return 0, 0, fmt.Errorf("suppressFD: dup stderr: %w", err)
	}

	if err := syscall.Dup2(int(null.Fd()), 1); err != nil {
		syscall.Close(savedStdout)
		syscall.Close(savedStderr)
		return 0, 0, fmt.Errorf("suppressFD: dup2 stdout: %w", err)
	}

	if err := syscall.Dup2(int(null.Fd()), 2); err != nil {
		syscall.Close(savedStdout)
		syscall.Close(savedStderr)
		return 0, 0, fmt.Errorf("suppressFD: dup2 stderr: %w", err)
	}

	return savedStdout, savedStderr, nil
}

// restoreFD restores fd 1 and fd 2 to their original destinations.
func restoreFD(savedStdout, savedStderr int) {
	syscall.Dup2(savedStdout, 1)
	syscall.Dup2(savedStderr, 2)
	syscall.Close(savedStdout)
	syscall.Close(savedStderr)
}

// Load downloads and loads the model
func (c *Client) Load(ctx context.Context) error {
	return c.LoadWithConfig(ctx, DefaultConfig())
}

// LoadWithConfig downloads and loads the model with custom config
func (c *Client) LoadWithConfig(ctx context.Context, cfg Config) error {
	if c.isLoaded {
		logger.Debug("LoadWithConfig: Model already loaded, skipping")
		return nil
	}

	// Install system (libraries + catalog + model)
	mp, err := installSystem(ctx, cfg.ModelSpec)
	if err != nil {
		return fmt.Errorf("failed to install system: %w", err)
	}

	c.modelPath = mp

	logger.Debug("LoadWithConfig: Initializing kronk")

	// Suppress OS-level stdout+stderr around kronk.Init.
	// llama.cpp writes load_backend lines directly to fd 1/2, bypassing Go.
	savedOut, savedErr, fdErr := suppressFD()
	if fdErr != nil {
		logger.Error("LoadWithConfig: suppressFD before Init: %v", fdErr)
	}
	initErr := kronk.Init(kronk.WithLogLevel(kronk.LogSilent))
	if fdErr == nil {
		restoreFD(savedOut, savedErr)
	}

	if initErr != nil {
		logger.Error("LoadWithConfig: Failed to init kronk: %v", initErr)
		return fmt.Errorf("failed to init kronk: %w", initErr)
	}

	kronkCfg := model.Config{
		ModelFiles:    c.modelPath.ModelFiles,
		ProjFile:      c.modelPath.ProjFile,
		ContextWindow: cfg.ContextWindow,
		CacheTypeK:    model.GGMLTypeF16,
		CacheTypeV:    model.GGMLTypeBF16,
		Log:           func(ctx context.Context, msg string, args ...any) {}, // Silent logger
	}

	// Suppress OS-level stdout+stderr around kronk.New.
	savedOut, savedErr, fdErr = suppressFD()
	if fdErr != nil {
		logger.Error("LoadWithConfig: suppressFD before New: %v", fdErr)
	}
	c.kronk, err = kronk.New(kronkCfg)
	if fdErr == nil {
		restoreFD(savedOut, savedErr)
	}

	if err != nil {
		logger.Error("LoadWithConfig: Failed to create kronk: %v", err)
		return fmt.Errorf("failed to create kronk: %w", err)
	}

	c.isLoaded = true

	info := c.kronk.ModelInfo()
	logger.Info("LoadWithConfig: Model loaded successfully - Type: %s, Context: %d", info.Type, c.kronk.ModelConfig().ContextWindow)

	return nil
}

// installSystem installs libraries, catalog, and downloads the model.
func installSystem(ctx context.Context, modelSpec ModelSpec) (models.Path, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Minute)
	defer cancel()

	silentLogger := func(ctx context.Context, msg string, args ...any) {}

	// Download libraries
	libsInstance, err := libs.New(libs.WithVersion(defaults.LibVersion("")))
	if err != nil {
		return models.Path{}, err
	}

	savedOut, savedErr, fdErr := suppressFD()
	if fdErr != nil {
		logger.Error("installSystem: suppressFD before libs.Download: %v", fdErr)
	}
	_, downloadErr := libsInstance.Download(ctx, silentLogger)
	if fdErr == nil {
		restoreFD(savedOut, savedErr)
	}

	if downloadErr != nil {
		return models.Path{}, fmt.Errorf("unable to install llama.cpp: %w", downloadErr)
	}

	// Download catalog
	ctlg, err := catalog.New()
	if err != nil {
		return models.Path{}, fmt.Errorf("unable to create catalog system: %w", err)
	}

	savedOut, savedErr, fdErr = suppressFD()
	if fdErr != nil {
		logger.Error("installSystem: suppressFD before catalog.Download: %v", fdErr)
	}
	catalogErr := ctlg.Download(ctx)
	if fdErr == nil {
		restoreFD(savedOut, savedErr)
	}

	if catalogErr != nil {
		return models.Path{}, fmt.Errorf("unable to download catalog: %w", catalogErr)
	}

	// Download model
	mdls, err := models.New()
	if err != nil {
		return models.Path{}, fmt.Errorf("unable to create models: %w", err)
	}

	savedOut, savedErr, fdErr = suppressFD()
	if fdErr != nil {
		logger.Error("installSystem: suppressFD before model download: %v", fdErr)
	}

	var mp models.Path
	switch {
	case modelSpec.SourceURL != "":
		mp, err = mdls.Download(ctx, silentLogger, modelSpec.SourceURL, "")

	case modelSpec.ModelID != "":
		mp, err = ctlg.DownloadModel(ctx, silentLogger, modelSpec.ModelID)

	default:
		if fdErr == nil {
			restoreFD(savedOut, savedErr)
		}
		return models.Path{}, fmt.Errorf("modelSpec requires either SourceURL or ModelID")
	}

	if fdErr == nil {
		restoreFD(savedOut, savedErr)
	}

	if err != nil {
		return models.Path{}, fmt.Errorf("unable to install model: %w", err)
	}

	return mp, nil
}

// Chat sends a message and returns the response
func (c *Client) Chat(ctx context.Context, messages []model.D) (string, error) {
	if !c.isLoaded {
		return "", fmt.Errorf("model not loaded")
	}

	d := model.D{
		"messages":    messages,
		"temperature": 0.7,
		"top_p":       0.9,
		"top_k":       40,
		"max_tokens":  1024,
	}

	resp, err := c.kronk.Chat(ctx, d)
	if err != nil {
		return "", err
	}

	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("no response from model")
	}

	return resp.Choices[0].Message.Content, nil
}

// ChatStream sends a message and streams the response (deprecated, use ChatStreaming instead)
func (c *Client) ChatStream(ctx context.Context, messages []model.D) (<-chan string, error) {
	if !c.isLoaded {
		return nil, fmt.Errorf("model not loaded")
	}

	d := model.D{
		"messages":    messages,
		"temperature": 0.7,
		"top_p":       0.9,
		"top_k":       40,
		"max_tokens":  1024,
		"stream":      true,
	}

	ch, err := c.kronk.ChatStreaming(ctx, d)
	if err != nil {
		return nil, err
	}

	streamCh := make(chan string, 64)

	go func() {
		defer close(streamCh)

		for resp := range ch {
			if len(resp.Choices) == 0 {
				continue
			}

			delta := resp.Choices[0].Delta
			if delta.Content != "" {
				streamCh <- delta.Content
			}

			if resp.Choices[0].FinishReason() == model.FinishReasonStop {
				return
			}
		}
	}()

	return streamCh, nil
}

// ChatStreaming returns the raw kronk streaming channel
func (c *Client) ChatStreaming(ctx context.Context, d model.D) (<-chan model.ChatResponse, error) {
	if !c.isLoaded {
		return nil, fmt.Errorf("model not loaded")
	}

	return c.kronk.ChatStreaming(ctx, d)
}

// Embeddings generates embeddings for text
func (c *Client) Embeddings(ctx context.Context, d map[string]any) (*EmbeddingsResponse, error) {
	logger.Debug("Embeddings: Called (isLoaded=%v, kronk=%v)", c.isLoaded, c.kronk != nil)
	if !c.isLoaded {
		return nil, fmt.Errorf("model not loaded (isLoaded=false)")
	}
	if c.kronk == nil {
		return nil, fmt.Errorf("kronk instance is nil")
	}

	logger.Debug("Embeddings: Calling kronk.Embeddings with input: %v", d["input"])
	resp, err := c.kronk.Embeddings(ctx, d)
	if err != nil {
		logger.Error("Embeddings: kronk.Embeddings returned error: %v", err)
		return nil, err
	}

	result := &EmbeddingsResponse{
		Data: make([]EmbeddingData, len(resp.Data)),
	}
	for i, item := range resp.Data {
		result.Data[i] = EmbeddingData{
			Embedding: item.Embedding,
			Index:     item.Index,
		}
	}

	logger.Debug("Embeddings: Successfully generated %d embeddings", len(result.Data))
	return result, nil
}

// EmbeddingsResponse holds embedding response
type EmbeddingsResponse struct {
	Data []EmbeddingData
}

// EmbeddingData holds a single embedding
type EmbeddingData struct {
	Embedding []float32
	Index     int
}

// Rerank reranks documents based on query relevance
func (c *Client) Rerank(ctx context.Context, d map[string]any) (*RerankResponse, error) {
	if !c.isLoaded {
		return nil, fmt.Errorf("model not loaded")
	}

	resp, err := c.kronk.Rerank(ctx, d)
	if err != nil {
		return nil, err
	}

	result := &RerankResponse{
		Results: make([]RerankResult, len(resp.Data)),
	}
	for i, item := range resp.Data {
		result.Results[i] = RerankResult{
			Index:          item.Index,
			RelevanceScore: item.RelevanceScore,
			Document:       item.Document,
		}
	}

	return result, nil
}

// RerankResponse holds rerank response
type RerankResponse struct {
	Results []RerankResult
}

// RerankResult holds a single rerank result
type RerankResult struct {
	Index          int
	RelevanceScore float32
	Document       string
}

// Unload unloads the model from memory
func (c *Client) Unload(ctx context.Context) error {
	logger.Debug("Unload: Called (isLoaded=%v, kronk=%v)", c.isLoaded, c.kronk != nil)
	if !c.isLoaded || c.kronk == nil {
		logger.Debug("Unload: Model not loaded or kronk is nil, skipping")
		return nil
	}

	logger.Info("Unload: Unloading model...")

	savedOut, savedErr, fdErr := suppressFD()
	if fdErr != nil {
		logger.Error("Unload: suppressFD: %v", fdErr)
	}
	err := c.kronk.Unload(ctx)
	if fdErr == nil {
		restoreFD(savedOut, savedErr)
	}

	if err != nil {
		logger.Error("Unload: Failed to unload model: %v", err)
		return fmt.Errorf("failed to unload model: %w", err)
	}

	c.isLoaded = false
	logger.Info("Unload: Model unloaded successfully")

	return nil
}

// IsLoaded returns true if the model is loaded
func (c *Client) IsLoaded() bool {
	return c.isLoaded
}

// GetModelName returns the model name
func (c *Client) GetModelName() string {
	return c.modelName
}

// GetSystemInfo returns system information
func (c *Client) GetSystemInfo() map[string]any {
	if !c.isLoaded || c.kronk == nil {
		return nil
	}

	info := c.kronk.SystemInfo()
	result := make(map[string]any)
	for k, v := range info {
		result[k] = v
	}
	return result
}

// SimpleChat is a convenience method for single-turn chat
func (c *Client) SimpleChat(ctx context.Context, userMessage string) (string, error) {
	messages := []model.D{
		{"role": "system", "content": "You are waka, a helpful AI assistant."},
		{"role": "user", "content": userMessage},
	}

	return c.Chat(ctx, messages)
}

// SimpleChatStream is a convenience method for streaming single-turn chat
func (c *Client) SimpleChatStream(ctx context.Context, userMessage string) (<-chan string, error) {
	messages := []model.D{
		{"role": "system", "content": "You are waka, a helpful AI assistant."},
		{"role": "user", "content": userMessage},
	}

	return c.ChatStream(ctx, messages)
}

// WaitForModel waits for the model to be ready with timeout
func (c *Client) WaitForModel(ctx context.Context, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for model")
		case <-ticker.C:
			if c.isLoaded {
				return nil
			}
		}
	}
}
