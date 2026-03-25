package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ardanlabs/kronk/sdk/kronk"
	"github.com/ardanlabs/kronk/sdk/kronk/model"
	"github.com/ardanlabs/kronk/sdk/tools/defaults"
	"github.com/ardanlabs/kronk/sdk/tools/libs"
	"github.com/ardanlabs/kronk/sdk/tools/models"
	"github.com/yourorg/waka/internal/logger"
	"github.com/yourorg/waka/pkg/rag/codegraph"
	"github.com/yourorg/waka/pkg/rag/git"
	"github.com/yourorg/waka/pkg/rag/web"
)

// Indexer indexes files for RAG
type Indexer struct {
	store          Store
	embedder       *Embedder
	rerankClient   *kronk.Kronk
	rootDir        string
	chunkSize      int
	chunkOverlap   int
	numWorkers     int
	webURLs        []string
}

// ModelSpecs holds model specifications for RAG
type ModelSpecs struct {
	EmbeddingModel string
	RerankModel    string
}

// DefaultModelSpecs returns default model specifications
func DefaultModelSpecs() ModelSpecs {
	return ModelSpecs{
		EmbeddingModel: "https://huggingface.co/ggml-org/embeddinggemma-300m-qat-q8_0-GGUF/resolve/main/embeddinggemma-300m-qat-Q8_0.gguf",
		RerankModel:    "https://huggingface.co/gpustack/bge-reranker-v2-m3-GGUF/resolve/main/bge-reranker-v2-m3-Q8_0.gguf",
	}
}

// IndexerConfig holds indexer configuration
type IndexerConfig struct {
	RootDir      string
	ChunkSize    int
	ChunkOverlap int
	ModelSpecs   ModelSpecs
	NumWorkers   int      // Number of concurrent workers (default: 4)
	WebURLs      []string // URLs to scrape and index
}

// NewIndexer creates a new indexer
func NewIndexer(store Store, embedder *Embedder, cfg IndexerConfig) (*Indexer, error) {
	if store == nil {
		return nil, fmt.Errorf("store is required")
	}
	if embedder == nil {
		return nil, fmt.Errorf("embedder is required")
	}
	if cfg.RootDir == "" {
		return nil, fmt.Errorf("root directory is required")
	}

	chunkSize := cfg.ChunkSize
	if chunkSize <= 0 {
		chunkSize = 500 // Default chunk size (characters)
	}

	chunkOverlap := cfg.ChunkOverlap
	if chunkOverlap <= 0 {
		chunkOverlap = 50 // Default overlap
	}

	numWorkers := cfg.NumWorkers
	if numWorkers <= 0 {
		numWorkers = 4 // Default to 4 workers
	}
	if numWorkers > 8 {
		numWorkers = 8 // Cap at 8 workers
	}

	// Don't load rerank model here - it will be loaded separately when needed
	// This avoids conflicts with the embedding model
	var rerankClient *kronk.Kronk

	return &Indexer{
		store:        store,
		embedder:     embedder,
		rerankClient: rerankClient,
		rootDir:      cfg.RootDir,
		chunkSize:    chunkSize,
		chunkOverlap: chunkOverlap,
		numWorkers:   numWorkers,
		webURLs:      cfg.WebURLs,
	}, nil
}

// loadRerankModel downloads and loads the rerank model
func loadRerankModel(modelURL string) (*kronk.Kronk, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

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

	logger.Info("Indexer: Rerank model loaded successfully")
	return krn, nil
}

// SetRerankClient sets the rerank client
func (i *Indexer) SetRerankClient(client *kronk.Kronk) {
	i.rerankClient = client
}

// IndexResult holds indexing results
type IndexResult struct {
	FilesIndexed   int
	ChunksCreated  int
	Errors         []string
	Duration       time.Duration
}

// Index indexes all files in the root directory using concurrent workers
func (i *Indexer) Index(ctx context.Context) (*IndexResult, error) {
	startTime := time.Now()
	result := &IndexResult{}

	logger.Info("Indexer: Starting indexing of %s with %d workers", i.rootDir, i.numWorkers)
	fmt.Println("Indexer: Scanning files...")

	// Phase 1: Collect all chunks
	type fileChunk struct {
		path   string
		chunks []*Document
	}
	
	allChunks := make([]fileChunk, 0)
	
	err := filepath.WalkDir(i.rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("error accessing %s: %v", path, err))
			return nil
		}

		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" ||
				name == "__pycache__" || name == "dist" || name == "build" {
				return filepath.SkipDir
			}
			return nil
		}

		if !shouldIndex(path) {
			return nil
		}

		chunks, err := i.chunkFile(path)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("error chunking %s: %v", path, err))
			return nil
		}
		
		if len(chunks) > 0 {
			allChunks = append(allChunks, fileChunk{path: path, chunks: chunks})
			result.FilesIndexed++
			result.ChunksCreated += len(chunks)
		}
		
		return nil
	})
	
	if err != nil {
		return result, err
	}

	fmt.Printf("Indexer: Found %d files, %d chunks to embed\n", result.FilesIndexed, result.ChunksCreated)

	// Phase 1.5: Index git history if available
	if git.IsGitRepo(i.rootDir) {
		fmt.Println("Indexer: Git repository detected, indexing git history...")
		gitChunks, err := i.indexGitHistory(ctx)
		if err != nil {
			logger.Error("Indexer: Failed to index git history: %v", err)
			result.Errors = append(result.Errors, fmt.Sprintf("git indexing error: %v", err))
		} else {
			if len(gitChunks) > 0 {
				allChunks = append(allChunks, fileChunk{path: "git:history", chunks: gitChunks})
				result.ChunksCreated += len(gitChunks)
				fmt.Printf("Indexer: Indexed %d git history chunks\n", len(gitChunks))
			}
		}
	}

	// Phase 1.6: Build code graph for cross-file context
	fmt.Println("Indexer: Building code graph...")
	codeGraphChunks, err := i.buildCodeGraph(ctx)
	if err != nil {
		logger.Error("Indexer: Failed to build code graph: %v", err)
		result.Errors = append(result.Errors, fmt.Sprintf("code graph error: %v", err))
	} else {
		if len(codeGraphChunks) > 0 {
			allChunks = append(allChunks, fileChunk{path: "codegraph", chunks: codeGraphChunks})
			result.ChunksCreated += len(codeGraphChunks)
			fmt.Printf("Indexer: Indexed %d code graph chunks\n", len(codeGraphChunks))
		}
	}

	// Phase 1.7: Scrape web pages if URLs provided
	if len(i.webURLs) > 0 {
		fmt.Printf("Indexer: Scraping %d web pages...\n", len(i.webURLs))
		webChunks, err := i.scrapeWebPages(ctx)
		if err != nil {
			logger.Error("Indexer: Failed to scrape web pages: %v", err)
			result.Errors = append(result.Errors, fmt.Sprintf("web scraping error: %v", err))
		} else {
			if len(webChunks) > 0 {
				allChunks = append(allChunks, fileChunk{path: "web", chunks: webChunks})
				result.ChunksCreated += len(webChunks)
				fmt.Printf("Indexer: Indexed %d web page chunks\n", len(webChunks))
			}
		}
	}

	// Phase 2: Embed chunks concurrently
	chunkChan := make(chan *Document, 100)
	resultChan := make(chan *Document, 100)
	errChan := make(chan error, i.numWorkers)
	
	var wg sync.WaitGroup
	for w := 0; w < i.numWorkers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for chunk := range chunkChan {
				embedCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
				embedding, err := i.embedder.Embed(embedCtx, chunk.Content)
				cancel()
				
				if err != nil {
					errChan <- fmt.Errorf("worker %d: %w", workerID, err)
					continue
				}
				
				chunk.Embedding = embedding
				resultChan <- chunk
			}
		}(w)
	}
	
	// Send chunks to workers
	go func() {
		for _, fc := range allChunks {
			for _, chunk := range fc.chunks {
				select {
				case <-ctx.Done():
					close(chunkChan)
					return
				case chunkChan <- chunk:
				}
			}
		}
		close(chunkChan)
	}()
	
	// Close channels when workers finish
	go func() {
		wg.Wait()
		close(resultChan)
		close(errChan)
	}()
	
	// Collect results
	embeddedCount := 0
	for chunk := range resultChan {
		i.store.Add(chunk)
		embeddedCount++
		if embeddedCount % 50 == 0 {
			fmt.Printf("Indexer: Embedded %d/%d chunks...\n", embeddedCount, result.ChunksCreated)
		}
	}
	
	// Collect errors
	for err := range errChan {
		result.Errors = append(result.Errors, err.Error())
	}

	result.Duration = time.Since(startTime)
	logger.Info("Indexer: Completed - %d files, %d chunks, %d errors in %v",
		result.FilesIndexed, result.ChunksCreated, len(result.Errors), result.Duration)

	return result, nil
}

// chunkFile splits a file into chunks
func (i *Indexer) chunkFile(path string) ([]*Document, error) {
	ext := strings.ToLower(filepath.Ext(path))

	// Handle PDF files specially
	if ext == ".pdf" {
		ctx := context.Background()
		extractor := NewPDFExtractor(i.chunkSize, i.chunkOverlap, 100)
		return extractor.ExtractPDF(ctx, path)
	}

	// For text-based files, read and chunk normally
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	text := string(content)
	chunks := make([]*Document, 0)

	// Split by lines first to preserve code structure
	lines := strings.Split(text, "\n")
	currentChunk := ""
	currentLine := 0
	chunkIndex := 0

	for _, line := range lines {
		if len(currentChunk)+len(line) > i.chunkSize && len(currentChunk) > 0 {
			// Save current chunk
			doc := i.createDocument(path, currentChunk, currentLine, chunkIndex)
			chunks = append(chunks, doc)
			chunkIndex++

			// Keep overlap
			overlapLines := strings.Split(currentChunk, "\n")
			overlapStart := len(overlapLines) - (i.chunkOverlap / 20) // Rough estimate
			if overlapStart < 0 {
				overlapStart = 0
			}
			currentChunk = strings.Join(overlapLines[overlapStart:], "\n")
			currentLine = currentLine + len(overlapLines) - overlapStart
		}

		currentChunk += line + "\n"
	}

	// Add final chunk
	if len(currentChunk) > 0 {
		doc := i.createDocument(path, currentChunk, currentLine, chunkIndex)
		chunks = append(chunks, doc)
	}

	return chunks, nil
}

// createDocument creates a document from a chunk
func (i *Indexer) createDocument(path, content string, lineStart, chunkIndex int) *Document {
	// Generate unique ID
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", path, chunkIndex)))
	id := hex.EncodeToString(hash[:8])

	lines := strings.Count(content, "\n")

	return &Document{
		ID:      id,
		Content: strings.TrimSpace(content),
		Metadata: DocumentMetadata{
			FilePath:   path,
			LineStart:  lineStart,
			LineEnd:    lineStart + lines,
			IndexedAt:  time.Now(),
			ChunkIndex: chunkIndex,
		},
	}
}

// shouldIndex checks if a file should be indexed
func shouldIndex(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))

	// Code files to index
	codeExts := map[string]bool{
		// Go
		".go": true,
		// Python
		".py": true,
		// JavaScript/TypeScript
		".js": true, ".ts": true, ".jsx": true, ".tsx": true,
		// Java
		".java": true,
		// C/C++
		".c": true, ".cpp": true, ".h": true, ".hpp": true,
		// Rust
		".rs": true,
		// Ruby
		".rb": true,
		// PHP
		".php": true,
		// Shell
		".sh": true, ".bash": true, ".zsh": true,
		// Config
		".yaml": true, ".yml": true, ".json": true, ".toml": true,
		// Markdown
		".md": true, ".markdown": true,
		// SQL
		".sql": true,
		// HTML/CSS
		".html": true, ".css": true, ".scss": true,
		// PDF documents
		".pdf": true,
	}

	result := codeExts[ext]
	return result
}

// SearchQuery performs a RAG search
func (i *Indexer) SearchQuery(ctx context.Context, query string, topK int, topN int) (string, error) {
	// Generate query embedding
	queryEmbedding, err := i.embedder.Embed(ctx, query)
	if err != nil {
		return "", fmt.Errorf("failed to embed query: %w", err)
	}

	// Search vector store
	searchQuery := &SearchQuery{
		Embedding: queryEmbedding,
		TopK:      topK,
	}

	results, err := i.store.Search(searchQuery)
	if err != nil {
		return "", fmt.Errorf("search failed: %w", err)
	}

	if len(results) == 0 {
		return "", nil
	}

	// Rerank results if rerank model is available
	if i.rerankClient != nil {
		reranker, err := NewReranker(i.rerankClient)
		if err != nil {
			logger.Error("SearchQuery: Failed to create reranker: %v", err)
			// Fall back to non-reranked results
			return BuildContextFromSearchResults(results, 1000), nil
		}

		reranked, err := reranker.Rerank(ctx, query, results, topN)
		if err != nil {
			logger.Error("SearchQuery: Rerank failed: %v", err)
			return BuildContextFromSearchResults(results, 1000), nil
		}

		return BuildContext(reranked, 1000), nil
	}

	// No rerank - return top results
	return BuildContextFromSearchResults(results, 1000), nil
}

// BuildContextFromSearchResults builds context from search results (without reranking)
func BuildContextFromSearchResults(results []*SearchResult, maxTokens int) string {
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

// indexGitHistory indexes git commit history
func (i *Indexer) indexGitHistory(ctx context.Context) ([]*Document, error) {
	extractor := git.NewGitExtractor(i.rootDir, 50) // Last 50 commits

	// Chunk commits for indexing
	commitDocs, err := extractor.ChunkCommits(ctx, 5) // 5 commits per chunk
	if err != nil {
		return nil, err
	}

	// Also index recent diffs
	diffs, err := extractor.ExtractRecentDiffs(ctx, 20) // Last 20 commits with diffs
	if err != nil {
		// Return commits even if diff fails
		return convertGitDocs(commitDocs), nil
	}

	diffDocs, err := extractor.ChunkDiffs(ctx, diffs, 2000)
	if err != nil {
		// Return commits even if diff docs fail
		return convertGitDocs(commitDocs), nil
	}

	// Convert git.Document to rag.Document and combine
	documents := convertGitDocs(commitDocs)
	documents = append(documents, convertGitDocs(diffDocs)...)

	return documents, nil
}

// convertGitDocs converts git.Document slices to rag.Document slices
func convertGitDocs(gitDocs []*git.Document) []*Document {
	documents := make([]*Document, len(gitDocs))
	for i, gd := range gitDocs {
		documents[i] = &Document{
			ID:      gd.ID,
			Content: gd.Content,
			Metadata: DocumentMetadata{
				FilePath:   gd.Metadata.FilePath,
				IndexedAt:  gd.Metadata.IndexedAt,
				ChunkIndex: gd.Metadata.ChunkIndex,
			},
		}
	}
	return documents
}

// buildCodeGraph builds and chunks the code graph
func (i *Indexer) buildCodeGraph(ctx context.Context) ([]*Document, error) {
	analyzer := codegraph.NewCodeAnalyzer(i.rootDir)
	
	fmt.Println("Indexer: Analyzing code...")
	graph, err := analyzer.Analyze(ctx)
	if err != nil {
		return nil, err
	}
	
	fmt.Printf("Indexer: Found %d files, %d packages, %d relationships\n",
		len(graph.Files), len(graph.Packages), len(graph.Relationships))

	// Convert codegraph.Document to rag.Document
	graphDocs := graph.ChunkGraph()
	fmt.Printf("Indexer: Created %d code graph chunks\n", len(graphDocs))
	
	documents := make([]*Document, len(graphDocs))
	for j, gd := range graphDocs {
		documents[j] = &Document{
			ID:      gd.ID,
			Content: gd.Content,
			Metadata: DocumentMetadata{
				FilePath:   gd.Metadata.FilePath,
				IndexedAt:  gd.Metadata.IndexedAt,
				ChunkIndex: gd.Metadata.ChunkIndex,
			},
		}
	}

	return documents, nil
}

// scrapeWebPages scrapes and chunks web pages
func (i *Indexer) scrapeWebPages(ctx context.Context) ([]*Document, error) {
	scraper := web.NewWebScraper(50, 1) // 50 pages max, depth 1
	
	pages, err := scraper.ScrapeMultiple(ctx, i.webURLs)
	if err != nil {
		return nil, err
	}

	// Chunk pages
	webDocs := scraper.ChunkPages(pages, 2000)
	
	// Convert web.Document to rag.Document
	documents := make([]*Document, len(webDocs))
	for j, wd := range webDocs {
		documents[j] = &Document{
			ID:      wd.ID,
			Content: wd.Content,
			Metadata: DocumentMetadata{
				FilePath:   wd.Metadata.FilePath,
				IndexedAt:  wd.Metadata.IndexedAt,
				ChunkIndex: wd.Metadata.ChunkIndex,
			},
		}
	}

	return documents, nil
}
