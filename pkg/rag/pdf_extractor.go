package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// PDFExtractor extracts text from PDF files
type PDFExtractor struct {
	maxChunkSize   int
	chunkOverlap   int
	minChunkSize   int
}

// NewPDFExtractor creates a new PDF extractor
func NewPDFExtractor(maxChunkSize, chunkOverlap, minChunkSize int) *PDFExtractor {
	if maxChunkSize <= 0 {
		maxChunkSize = 500
	}
	if chunkOverlap <= 0 {
		chunkOverlap = 50
	}
	if minChunkSize <= 0 {
		minChunkSize = 100
	}

	return &PDFExtractor{
		maxChunkSize: maxChunkSize,
		chunkOverlap: chunkOverlap,
		minChunkSize: minChunkSize,
	}
}

// ExtractPDF extracts text from a PDF file and chunks it
func (e *PDFExtractor) ExtractPDF(ctx context.Context, pdfPath string) ([]*Document, error) {
	// Extract text from PDF
	text, err := e.extractText(ctx, pdfPath)
	if err != nil {
		return nil, fmt.Errorf("failed to extract text from PDF: %w", err)
	}

	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("PDF contains no extractable text")
	}

	// Chunk the text intelligently
	chunks := e.smartChunk(text, pdfPath)

	return chunks, nil
}

// extractText extracts all text from a PDF
func (e *PDFExtractor) extractText(ctx context.Context, pdfPath string) (string, error) {
	// Get file info for context
	fileInfo, err := os.Stat(pdfPath)
	if err != nil {
		return "", err
	}

	// Open PDF file
	f, err := os.Open(pdfPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	// Create PDF context
	ctxModel, err := model.NewContext(f, model.NewDefaultConfiguration())
	if err != nil {
		return "", fmt.Errorf("failed to load PDF: %w", err)
	}

	// Extract text from all pages
	var textBuilder strings.Builder
	pageCount := ctxModel.PageCount

	for pageNum := 0; pageNum < pageCount; pageNum++ {
		reader, err := pdfcpu.ExtractPageContent(ctxModel, pageNum)
		if err != nil {
			continue // Skip pages that can't be extracted
		}

		if reader != nil {
			content, err := io.ReadAll(reader)
			if err == nil {
				textBuilder.Write(content)
				textBuilder.WriteString("\n")
			}
		}
	}

	text := textBuilder.String()

	// Log extraction info
	fmt.Printf("PDF: %s (%.2f MB, %d pages) - extracted %d characters\n",
		fileInfo.Name(),
		float64(fileInfo.Size())/1024/1024,
		pageCount,
		len(text))

	return text, nil
}

// smartChunk chunks text intelligently by sections/paragraphs
func (e *PDFExtractor) smartChunk(text, sourcePath string) []*Document {
	// First, split by potential section boundaries
	sections := e.splitBySections(text)

	chunks := make([]*Document, 0)
	chunkIndex := 0

	for _, section := range sections {
		// If section is small enough, use as-is
		if len(section) <= e.maxChunkSize {
			chunk := e.createChunk(section, sourcePath, chunkIndex)
			chunks = append(chunks, chunk)
			chunkIndex++
			continue
		}

		// Otherwise, split section into smaller chunks
		subChunks := e.splitLargeSection(section)
		for _, subChunk := range subChunks {
			chunk := e.createChunk(subChunk, sourcePath, chunkIndex)
			chunks = append(chunks, chunk)
			chunkIndex++
		}
	}

	// Apply overlap between chunks
	if e.chunkOverlap > 0 && len(chunks) > 1 {
		chunks = e.applyOverlap(chunks)
	}

	fmt.Printf("PDF chunking: %d sections → %d chunks\n", len(sections), len(chunks))

	return chunks
}

// splitBySections splits text by section boundaries
func (e *PDFExtractor) splitBySections(text string) []string {
	// Split by common section markers
	markers := []string{
		"\n\n\n", // Multiple newlines (section break)
		"\n\n",   // Paragraph break
		"\n# ",   // Markdown header
		"\n## ",  // Markdown subheader
		"\n### ", // Markdown sub-subheader
		"\nCHAPTER", // Chapter marker
		"\nSection", // Section marker
	}

	sections := []string{text}

	for _, marker := range markers {
		newSections := make([]string, 0)
		for _, section := range sections {
			parts := strings.Split(section, marker)
			for _, part := range parts {
				part = strings.TrimSpace(part)
				if len(part) >= e.minChunkSize {
					newSections = append(newSections, part)
				}
			}
		}
		if len(newSections) > 0 {
			sections = newSections
		}
	}

	return sections
}

// splitLargeSection splits a large section into smaller chunks
func (e *PDFExtractor) splitLargeSection(section string) []string {
	chunks := make([]string, 0)

	// Try to split by sentences first
	sentences := strings.Split(section, ". ")

	currentChunk := ""
	for _, sentence := range sentences {
		sentence = strings.TrimSpace(sentence)
		if sentence == "" {
			continue
		}

		// Add period back if it's not the last sentence
		if !strings.HasSuffix(sentence, ".") {
			sentence += "."
		}

		testChunk := currentChunk
		if testChunk == "" {
			testChunk = sentence
		} else {
			testChunk = currentChunk + " " + sentence
		}

		if len(testChunk) <= e.maxChunkSize {
			currentChunk = testChunk
		} else {
			// Save current chunk and start new one
			if len(currentChunk) >= e.minChunkSize {
				chunks = append(chunks, currentChunk)
			}
			currentChunk = sentence
		}
	}

	// Add remaining chunk
	if len(currentChunk) >= e.minChunkSize {
		chunks = append(chunks, currentChunk)
	}

	// If sentence splitting didn't work well, fall back to character-based
	if len(chunks) == 0 {
		chunks = e.splitByCharacters(section)
	}

	return chunks
}

// splitByCharacters splits text by character count
func (e *PDFExtractor) splitByCharacters(text string) []string {
	chunks := make([]string, 0)

	for i := 0; i < len(text); i += e.maxChunkSize - e.chunkOverlap {
		end := i + e.maxChunkSize
		if end > len(text) {
			end = len(text)
		}

		chunk := text[i:end]
		if len(strings.TrimSpace(chunk)) >= e.minChunkSize {
			chunks = append(chunks, chunk)
		}

		if end >= len(text) {
			break
		}
	}

	return chunks
}

// applyOverlap applies overlap between chunks
func (e *PDFExtractor) applyOverlap(chunks []*Document) []*Document {
	if len(chunks) <= 1 {
		return chunks
	}

	overlapped := make([]*Document, len(chunks))
	for i, chunk := range chunks {
		// Copy chunk
		newChunk := &Document{
			ID:        chunk.ID,
			Content:   chunk.Content,
			Embedding: chunk.Embedding,
			Metadata:  chunk.Metadata,
		}

		// Add overlap from previous chunk
		if i > 0 && e.chunkOverlap > 0 {
			prevContent := chunks[i-1].Content
			overlapStart := len(prevContent) - e.chunkOverlap
			if overlapStart < 0 {
				overlapStart = 0
			}
			overlapText := prevContent[overlapStart:]

			// Prepend overlap
			newChunk.Content = overlapText + "\n... (continued) ...\n" + newChunk.Content
		}

		overlapped[i] = newChunk
	}

	return overlapped
}

// createChunk creates a document chunk from text
func (e *PDFExtractor) createChunk(content, sourcePath string, chunkIndex int) *Document {
	// Generate unique ID
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", sourcePath, chunkIndex)))
	id := hex.EncodeToString(hash[:8])

	// Count lines
	lineCount := strings.Count(content, "\n") + 1

	return &Document{
		ID:      id,
		Content: content,
		Metadata: DocumentMetadata{
			FilePath:   sourcePath,
			LineStart:  chunkIndex * lineCount,
			LineEnd:    (chunkIndex + 1) * lineCount,
			IndexedAt:  time.Now(),
			ChunkIndex: chunkIndex,
		},
	}
}

// ExtractTextFromFile extracts text from any supported file
func ExtractTextFromFile(ctx context.Context, filePath string) (string, error) {
	ext := strings.ToLower(filepath.Ext(filePath))

	switch ext {
	case ".pdf":
		extractor := NewPDFExtractor(500, 50, 100)
		text, err := extractor.extractText(ctx, filePath)
		if err != nil {
			return "", err
		}
		return text, nil

	default:
		// For text-based files, read directly
		content, err := os.ReadFile(filePath)
		if err != nil {
			return "", err
		}
		return string(content), nil
	}
}
