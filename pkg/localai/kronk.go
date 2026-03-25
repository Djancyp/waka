package localai

import (
	"context"
	"fmt"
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
	kronk      *kronk.Kronk
	modelPath  models.Path
	isLoaded   bool
	modelName  string
}

// NewClient creates a new local AI client
func NewClient(cfg Config) (*Client, error) {
	client := &Client{
		modelName: "local",
		isLoaded:  false,
	}

	return client, nil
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

	logger.Info("LoadWithConfig: Starting model load")

	// Install system (libraries + catalog + model)
	mp, err := installSystem(ctx, cfg.ModelSpec)
	if err != nil {
		return fmt.Errorf("failed to install system: %w", err)
	}

	// Store model path
	c.modelPath = mp

	// Load model
	logger.Debug("LoadWithConfig: Initializing kronk")

	if err := kronk.Init(kronk.WithLogLevel(kronk.LogSilent)); err != nil {
		logger.Error("LoadWithConfig: Failed to init kronk: %v", err)
		return fmt.Errorf("failed to init kronk: %w", err)
	}

	kronkCfg := model.Config{
		ModelFiles:    c.modelPath.ModelFiles,
		ProjFile:      c.modelPath.ProjFile,
		ContextWindow: cfg.ContextWindow,
		CacheTypeK:    model.GGMLTypeF16,
		CacheTypeV:    model.GGMLTypeBF16,
		Log:           func(ctx context.Context, msg string, args ...any) {}, // Silent logger
	}

	c.kronk, err = kronk.New(kronkCfg)
	if err != nil {
		logger.Error("LoadWithConfig: Failed to create kronk: %v", err)
		return fmt.Errorf("failed to create kronk: %w", err)
	}

	c.isLoaded = true

	// Display model info (only to logger, not stdout)
	info := c.kronk.ModelInfo()
	logger.Info("LoadWithConfig: Model loaded successfully - Type: %s, Context: %d", info.Type, c.kronk.ModelConfig().ContextWindow)

	return nil
}

// installSystem installs libraries, catalog, and downloads the model.
// Based on kronk-example pattern.
func installSystem(ctx context.Context, modelSpec ModelSpec) (models.Path, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Minute)
	defer cancel()

	// Download libraries
	libsInstance, err := libs.New(libs.WithVersion(defaults.LibVersion("")))
	if err != nil {
		return models.Path{}, err
	}

	silentLogger := func(ctx context.Context, msg string, args ...any) {}
	if _, err := libsInstance.Download(ctx, silentLogger); err != nil {
		return models.Path{}, fmt.Errorf("unable to install llama.cpp: %w", err)
	}

	// Download catalog (optional, for Jinja templates)
	ctlg, err := catalog.New()
	if err != nil {
		return models.Path{}, fmt.Errorf("unable to create catalog system: %w", err)
	}

	if err := ctlg.Download(ctx); err != nil {
		return models.Path{}, fmt.Errorf("unable to download catalog: %w", err)
	}

	// Download model
	mdls, err := models.New()
	if err != nil {
		return models.Path{}, fmt.Errorf("unable to create models: %w", err)
	}

	var mp models.Path
	switch {
	case modelSpec.SourceURL != "":
		mp, err = mdls.Download(ctx, silentLogger, modelSpec.SourceURL, "")

	case modelSpec.ModelID != "":
		mp, err = ctlg.DownloadModel(ctx, silentLogger, modelSpec.ModelID)

	default:
		return models.Path{}, fmt.Errorf("modelSpec requires either SourceURL or ModelID")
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

	// Convert kronk stream to string stream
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

	// Convert kronk response to our format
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

	// Convert response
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

	fmt.Println("\n🦅 Unloading model...")
	logger.Debug("Unload: Unloading kronk model")
	if err := c.kronk.Unload(ctx); err != nil {
		logger.Error("Unload: Failed to unload model: %v", err)
		return fmt.Errorf("failed to unload model: %w", err)
	}

	c.isLoaded = false
	logger.Debug("Unload: Model unloaded successfully")
	fmt.Println("  ✓ Model unloaded")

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
	// Convert map[string]string to map[string]any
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
