package rag

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ardanlabs/kronk/sdk/kronk"
)

// Reranker reranks search results using a cross-encoder model
type Reranker struct {
	rerankClient *kronk.Kronk
}

// NewReranker creates a new reranker
func NewReranker(rerankClient *kronk.Kronk) (*Reranker, error) {
	if rerankClient == nil {
		return nil, fmt.Errorf("rerank client is required")
	}

	return &Reranker{
		rerankClient: rerankClient,
	}, nil
}

// RerankResult represents a reranked result
type RerankResult struct {
	Document       *Document
	RelevanceScore float32
	OriginalRank   int
	NewRank        int
}

// Rerank reranks documents based on relevance to query
func (r *Reranker) Rerank(ctx context.Context, query string, results []*SearchResult, topN int) ([]*RerankResult, error) {
	if len(results) == 0 {
		return nil, nil
	}

	if topN <= 0 {
		topN = len(results)
	}

	// Extract documents for reranking
	documents := make([]string, len(results))
	for i, result := range results {
		documents[i] = result.Document.Content
	}

	// Use kronk's rerank API
	d := map[string]any{
		"query":     query,
		"documents": documents,
		"top_n":     topN,
	}

	resp, err := r.rerankClient.Rerank(ctx, d)
	if err != nil {
		// If rerank fails, fall back to original ranking
		return r.fallbackRerank(results, topN), nil
	}

	// Convert results
	reranked := make([]*RerankResult, len(resp.Data))
	for i, item := range resp.Data {
		origResult := results[item.Index]
		reranked[i] = &RerankResult{
			Document:       origResult.Document,
			RelevanceScore: item.RelevanceScore,
			OriginalRank:   origResult.Rank,
			NewRank:        i + 1,
		}
	}

	// Sort by relevance score (descending)
	sort.Slice(reranked, func(i, j int) bool {
		return reranked[i].RelevanceScore > reranked[j].RelevanceScore
	})

	// Update ranks
	for i, result := range reranked {
		result.NewRank = i + 1
	}

	return reranked, nil
}

// fallbackRerank provides a simple fallback when rerank model is unavailable
func (r *Reranker) fallbackRerank(results []*SearchResult, topN int) []*RerankResult {
	reranked := make([]*RerankResult, len(results))
	for i, result := range results {
		reranked[i] = &RerankResult{
			Document:       result.Document,
			RelevanceScore: result.Similarity,
			OriginalRank:   result.Rank,
			NewRank:        i + 1,
		}
	}

	if topN < len(reranked) {
		reranked = reranked[:topN]
	}

	return reranked
}

// RerankResponse holds rerank response
type RerankResponse struct {
	Data []RerankData
}

// RerankData holds a single rerank result
type RerankData struct {
	Index          int
	RelevanceScore float32
	Document       string
}

// BuildContext builds a context string from reranked results
func BuildContext(results []*RerankResult, maxTokens int) string {
	if len(results) == 0 {
		return ""
	}

	var builder strings.Builder
	builder.WriteString("Relevant context:\n\n")

	totalTokens := 0
	for i, result := range results {
		doc := result.Document
		content := doc.Content

		// Add file reference
		if doc.Metadata.FilePath != "" {
			builder.WriteString(fmt.Sprintf("[%d] %s", i+1, doc.Metadata.FilePath))
			if doc.Metadata.LineStart > 0 {
				builder.WriteString(fmt.Sprintf(" (lines %d-%d)", doc.Metadata.LineStart, doc.Metadata.LineEnd))
			}
			builder.WriteString(":\n")
		} else {
			builder.WriteString(fmt.Sprintf("[%d]:\n", i+1))
		}

		// Add content
		builder.WriteString(content)
		builder.WriteString("\n\n")

		// Rough token count (1 token ≈ 4 characters)
		totalTokens += len(content) / 4
		if totalTokens > maxTokens {
			break
		}
	}

	return builder.String()
}
