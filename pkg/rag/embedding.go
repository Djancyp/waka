package rag

import (
	"context"
	"fmt"
	"time"

	"github.com/yourorg/waka/internal/logger"
	"github.com/yourorg/waka/pkg/localai"
)

// Embedding represents a vector embedding
type Embedding struct {
	Vector    []float32
	Dimension int
}

// Document represents a document with its embedding
type Document struct {
	ID        string
	Content   string
	Embedding *Embedding
	Metadata  DocumentMetadata
}

// DocumentMetadata stores metadata about a document
type DocumentMetadata struct {
	FilePath    string
	LineStart   int
	LineEnd     int
	IndexedAt   time.Time
	ChunkIndex  int
}

// Embedder generates embeddings for text
type Embedder struct {
	client    *localai.Client
	dimension int
}

// NewEmbedder creates a new embedder
func NewEmbedder(client *localai.Client) (*Embedder, error) {
	if client == nil {
		return nil, fmt.Errorf("client is required")
	}

	return &Embedder{
		client:    client,
		dimension: 0, // Will be determined on first embedding
	}, nil
}

// Embed generates an embedding for the given text
func (e *Embedder) Embed(ctx context.Context, text string) (*Embedding, error) {
	// Use kronk's embedding API
	d := map[string]any{
		"input":              text,
		"truncate":           true,
		"truncate_direction": "right",
	}

	logger.Debug("Embedder: Generating embedding for text length %d", len(text))
	resp, err := e.client.Embeddings(ctx, d)
	if err != nil {
		logger.Error("Embedder: Embeddings API error: %v", err)
		return nil, fmt.Errorf("failed to generate embedding: %w", err)
	}

	if len(resp.Data) == 0 {
		logger.Error("Embedder: No embeddings returned")
		return nil, fmt.Errorf("no embeddings returned")
	}

	embedding := &Embedding{
		Vector:    resp.Data[0].Embedding,
		Dimension: len(resp.Data[0].Embedding),
	}

	logger.Debug("Embedder: Generated embedding with dimension %d", embedding.Dimension)

	// Cache dimension
	if e.dimension == 0 {
		e.dimension = embedding.Dimension
	}

	return embedding, nil
}

// EmbedBatch generates embeddings for multiple texts
func (e *Embedder) EmbedBatch(ctx context.Context, texts []string) ([]*Embedding, error) {
	d := map[string]any{
		"input":              texts,
		"truncate":           true,
		"truncate_direction": "right",
	}

	resp, err := e.client.Embeddings(ctx, d)
	if err != nil {
		return nil, fmt.Errorf("failed to generate batch embeddings: %w", err)
	}

	embeddings := make([]*Embedding, len(resp.Data))
	for i, item := range resp.Data {
		embeddings[i] = &Embedding{
			Vector:    item.Embedding,
			Dimension: len(item.Embedding),
		}
	}

	return embeddings, nil
}

// Dimension returns the embedding dimension
func (e *Embedder) Dimension() int {
	return e.dimension
}

// Similarity calculates cosine similarity between two vectors
func Similarity(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}

	var dotProduct, normA, normB float32
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (sqrt(normA) * sqrt(normB))
}

// sqrt calculates square root using Newton's method
func sqrt(x float32) float32 {
	if x == 0 {
		return 0
	}
	z := x
	for i := 0; i < 10; i++ {
		z = (z + x/z) / 2
	}
	return z
}
