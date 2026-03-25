package commands

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yourorg/waka/pkg/localai"
	"github.com/yourorg/waka/pkg/rag"
	"github.com/ardanlabs/kronk/sdk/kronk"
	"github.com/ardanlabs/kronk/sdk/kronk/model"
	"github.com/ardanlabs/kronk/sdk/tools/defaults"
	"github.com/ardanlabs/kronk/sdk/tools/libs"
	"github.com/ardanlabs/kronk/sdk/tools/models"
	"github.com/spf13/cobra"
)

var (
	ragIndexDir   string
	ragChunkSize  int
	ragChunkOverlap int
	ragTopK       int
	ragTopN       int
)

// ragCmd represents the RAG command
var ragCmd = &cobra.Command{
	Use:   "rag",
	Short: "RAG (Retrieval-Augmented Generation) commands",
	Long:  `Commands for indexing and searching your codebase with RAG.`,
}

// ragIndexCmd indexes the codebase
var ragIndexCmd = &cobra.Command{
	Use:   "index [directory]",
	Short: "Index codebase for RAG",
	Long:  `Index files in the specified directory (or current directory) for RAG search.`,
	RunE:  runRAGIndex,
}

// ragSearchCmd searches the index
var ragSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search indexed codebase",
	Long:  `Search the indexed codebase for relevant context.`,
	Args:  cobra.ExactArgs(1),
	RunE:  runRAGSearch,
}

// ragStatusCmd shows index status
var ragStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show index status",
	Long:  `Show the status of the RAG index.`,
	RunE:  runRAGStatus,
}

// ragClearCmd clears the index
var ragClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear the index",
	Long:  `Clear all indexed data.`,
	RunE:  runRAGClear,
}

// ragMigrateCmd migrates JSON index to SQLite
var ragMigrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Migrate JSON index to SQLite",
	Long:  `Migrate an existing JSON index to SQLite for better performance.`,
	RunE:  runRAGMigrate,
}

// ragScrapeCmd scrapes web pages
var ragScrapeCmd = &cobra.Command{
	Use:   "scrape",
	Short: "Scrape web pages",
	Long:  `Scrape and index web pages for RAG search.`,
	RunE:  runRAGScrape,
}

var ragWebURLs []string

func init() {
	rootCmd.AddCommand(ragCmd)

	ragCmd.AddCommand(ragIndexCmd)
	ragCmd.AddCommand(ragSearchCmd)
	ragCmd.AddCommand(ragStatusCmd)
	ragCmd.AddCommand(ragClearCmd)
	ragCmd.AddCommand(ragMigrateCmd)
	ragCmd.AddCommand(ragScrapeCmd)

	// Index flags
	ragIndexCmd.Flags().StringVarP(&ragIndexDir, "index-dir", "i", "", "Index directory")
	ragIndexCmd.Flags().IntVar(&ragChunkSize, "chunk-size", 500, "Chunk size in characters")
	ragIndexCmd.Flags().IntVar(&ragChunkOverlap, "chunk-overlap", 50, "Chunk overlap in characters")
	ragIndexCmd.Flags().StringSliceVar(&ragWebURLs, "web", []string{}, "Web URLs to scrape and index")

	// Search flags
	ragSearchCmd.Flags().IntVar(&ragTopK, "top-k", 10, "Number of initial search results")
	ragSearchCmd.Flags().IntVar(&ragTopN, "top-n", 3, "Number of results after reranking")

	// Scrape flags
	ragScrapeCmd.Flags().StringSliceVar(&ragWebURLs, "url", []string{}, "Web URLs to scrape")
	ragScrapeCmd.Flags().IntVar(&ragTopK, "max-pages", 50, "Maximum pages to scrape")
}

func getRAGConfig() (string, string, error) {
	// Get index directory
	indexDir := ragIndexDir
	if indexDir == "" {
		// Default to .waka/index in current directory
		cwd, err := os.Getwd()
		if err != nil {
			return "", "", fmt.Errorf("failed to get current directory: %w", err)
		}
		indexDir = filepath.Join(cwd, ".waka", "index")
	}

	// Get root directory from args
	rootDir := "."
	if len(os.Args) > 2 {
		// Check if there's a directory argument
		for i, arg := range os.Args {
			if arg == "index" && i+1 < len(os.Args) && !argHasPrefix(os.Args[i+1], "-") {
				rootDir = os.Args[i+1]
				break
			}
		}
	}

	return indexDir, rootDir, nil
}

func argHasPrefix(arg, prefix string) bool {
	return len(arg) > 0 && arg[0] == prefix[0]
}

func runRAGIndex(cmd *cobra.Command, args []string) error {
	indexDir, rootDir, err := getRAGConfig()
	if err != nil {
		return err
	}

	fmt.Printf("🦅 Indexing codebase in %s\n", rootDir)
	fmt.Printf("Index directory: %s\n\n", indexDir)

	ctx := context.Background()

	// Create vector store (SQLite)
	sqlitePath := filepath.Join(indexDir, "index.db")
	store, err := rag.NewSQLiteStore(sqlitePath)
	if err != nil {
		return fmt.Errorf("failed to create vector store: %w", err)
	}
	defer store.Close()

	// Load embedding model
	fmt.Println("Loading embedding model...")
	modelSpecs := rag.DefaultModelSpecs()
	embedClient, err := loadModelForEmbedding(ctx, modelSpecs.EmbeddingModel)
	if err != nil {
		return fmt.Errorf("failed to load embedding model: %w", err)
	}
	fmt.Println("✓ Embedding model loaded, isLoaded:", embedClient.IsLoaded())
	defer func() {
		fmt.Println("Unloading embedding model...")
		embedClient.Unload(ctx)
	}()

	// Create embedder
	fmt.Println("Creating embedder...")
	embedder, err := rag.NewEmbedder(embedClient)
	if err != nil {
		return fmt.Errorf("failed to create embedder: %w", err)
	}
	fmt.Println("✓ Embedder created")

	// Create indexer (will load rerank model)
	fmt.Println("Creating indexer...")
	indexer, err := rag.NewIndexer(store, embedder, rag.IndexerConfig{
		RootDir:      rootDir,
		ChunkSize:    ragChunkSize,
		ChunkOverlap: ragChunkOverlap,
		ModelSpecs:   modelSpecs,
	})
	if err != nil {
		fmt.Printf("ERROR creating indexer: %v\n", err)
		return fmt.Errorf("failed to create indexer: %w", err)
	}
	fmt.Println("✓ Indexer created")

	// Index files
	fmt.Println("Indexing files...")
	result, err := indexer.Index(ctx)
	if err != nil {
		return fmt.Errorf("indexing failed: %w", err)
	}

	// Save index
	if err := store.Save(); err != nil {
		return fmt.Errorf("failed to save index: %w", err)
	}

	// Print results
	fmt.Println("\n✅ Indexing complete!")
	fmt.Printf("  Files indexed: %d\n", result.FilesIndexed)
	fmt.Printf("  Chunks created: %d\n", result.ChunksCreated)
	fmt.Printf("  Errors: %d\n", len(result.Errors))
	fmt.Printf("  Duration: %v\n", result.Duration)

	if len(result.Errors) > 0 {
		fmt.Println("\nErrors:")
		for _, err := range result.Errors {
			fmt.Printf("  - %s\n", err)
		}
	}

	return nil
}

// loadModelForEmbedding loads a model for embedding generation
func loadModelForEmbedding(ctx context.Context, modelURL string) (*localai.Client, error) {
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

func runRAGSearch(cmd *cobra.Command, args []string) error {
	query := args[0]
	indexDir, _, err := getRAGConfig()
	if err != nil {
		return err
	}

	fmt.Printf("🦅 Searching for: %s\n\n", query)

	ctx := context.Background()

	// Load vector store (SQLite)
	sqlitePath := filepath.Join(indexDir, "index.db")
	store, err := rag.NewSQLiteStore(sqlitePath)
	if err != nil {
		return fmt.Errorf("failed to load vector store: %w", err)
	}
	defer store.Close()

	if store.Count() == 0 {
		return fmt.Errorf("index is empty. Run 'waka rag index' first")
	}

	// Load embedding model
	fmt.Println("Loading embedding model...")
	modelSpecs := rag.DefaultModelSpecs()
	embedClient, err := loadModelForEmbedding(ctx, modelSpecs.EmbeddingModel)
	if err != nil {
		return fmt.Errorf("failed to load embedding model: %w", err)
	}
	defer embedClient.Unload(ctx)

	// Create embedder
	embedder, err := rag.NewEmbedder(embedClient)
	if err != nil {
		return fmt.Errorf("failed to create embedder: %w", err)
	}

	// Load rerank model for search
	fmt.Println("Loading rerank model...")
	rerankClient, err := loadRerankModelForSearch(ctx, modelSpecs.RerankModel)
	if err != nil {
		fmt.Printf("Warning: Failed to load rerank model: %v (search will use similarity ranking)\n", err)
	}
	if rerankClient != nil {
		defer rerankClient.Unload(ctx)
	}

	// Create indexer
	indexer, err := rag.NewIndexer(store, embedder, rag.IndexerConfig{
		RootDir:      ".",
		ModelSpecs:   modelSpecs,
	})
	if err != nil {
		return fmt.Errorf("failed to create indexer: %w", err)
	}
	// Override the rerank client
	indexer.SetRerankClient(rerankClient)

	// Search
	startTime := time.Now()
	fmt.Println("Searching...")
	embedCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	context, err := indexer.SearchQuery(embedCtx, query, ragTopK, ragTopN)
	cancel()
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}

	if context == "" {
		fmt.Println("No relevant results found.")
		return nil
	}

	fmt.Println(context)
	fmt.Printf("\nSearch completed in %v\n", time.Since(startTime))

	return nil
}

// loadRerankModelForSearch loads the rerank model
func loadRerankModelForSearch(ctx context.Context, modelURL string) (*kronk.Kronk, error) {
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

func runRAGStatus(cmd *cobra.Command, args []string) error {
	indexDir, _, err := getRAGConfig()
	if err != nil {
		return err
	}

	fmt.Println("🦅 RAG Index Status")
	fmt.Println("==================")

	// Check for SQLite index
	sqlitePath := filepath.Join(indexDir, "index.db")
	if _, err := os.Stat(sqlitePath); os.IsNotExist(err) {
		// Check for legacy JSON index
		jsonPath := filepath.Join(indexDir, "index.json")
		if _, err := os.Stat(jsonPath); os.IsNotExist(err) {
			fmt.Println("\nIndex does not exist.")
			fmt.Println("Run 'waka rag index' to create an index.")
			return nil
		}
		fmt.Println("\n⚠️  Legacy JSON index found.")
		fmt.Println("Run 'waka rag migrate' to convert to SQLite for better performance.")
		return nil
	}

	// Load SQLite store
	store, err := rag.NewSQLiteStore(sqlitePath)
	if err != nil {
		return fmt.Errorf("failed to load vector store: %w", err)
	}
	defer store.Close()

	fmt.Printf("\nIndex directory: %s\n", indexDir)
	fmt.Printf("Documents indexed: %d\n", store.Count())

	// Get database file info
	info, err := os.Stat(sqlitePath)
	if err == nil {
		fmt.Printf("Database size: %v\n", formatSize(info.Size()))
		fmt.Printf("Last updated: %s\n", info.ModTime().Format("2006-01-02 15:04:05"))
		fmt.Println("\n✅ Using SQLite storage (optimized)")
	}

	return nil
}

func runRAGClear(cmd *cobra.Command, args []string) error {
	indexDir, _, err := getRAGConfig()
	if err != nil {
		return err
	}

	fmt.Printf("🦅 Clearing index at %s\n\n", indexDir)

	// Remove index file
	indexFile := filepath.Join(indexDir, "index.json")
	if err := os.Remove(indexFile); err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("failed to remove index: %w", err)
		}
	}

	fmt.Println("✅ Index cleared successfully.")
	return nil
}

func runRAGMigrate(cmd *cobra.Command, args []string) error {
	indexDir, _, err := getRAGConfig()
	if err != nil {
		return err
	}

	fmt.Println("🦅 Migrating JSON index to SQLite")
	fmt.Println("=================================")

	jsonFile := filepath.Join(indexDir, "index.json")
	sqliteFile := filepath.Join(indexDir, "index.db")

	// Check if JSON index exists
	if _, err := os.Stat(jsonFile); os.IsNotExist(err) {
		fmt.Println("\nJSON index not found.")
		fmt.Println("Run 'waka rag index' first to create an index.")
		return nil
	}

	// Check if SQLite already exists
	if _, err := os.Stat(sqliteFile); err == nil {
		fmt.Printf("\nSQLite index already exists: %s\n", sqliteFile)
		fmt.Println("Remove it first to migrate again.")
		return nil
	}

	fmt.Printf("\nMigrating %s → %s\n\n", jsonFile, sqliteFile)

	// Perform migration
	result, err := rag.MigrateJSONToSQLite(indexDir, sqliteFile)
	if err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}

	fmt.Println("✅ Migration complete!")
	fmt.Printf("  Documents found: %d\n", result.DocumentsFound)
	fmt.Printf("  Documents migrated: %d\n", result.DocumentsMigrated)
	fmt.Printf("  SQLite database: %s\n", sqliteFile)
	fmt.Printf("  Size: %v\n", formatSize(getFileSize(sqliteFile)))

	return nil
}

func getFileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
	)

	if bytes >= MB {
		return fmt.Sprintf("%.2f MB", float64(bytes)/MB)
	}
	if bytes >= KB {
		return fmt.Sprintf("%.2f KB", float64(bytes)/KB)
	}
	return fmt.Sprintf("%d bytes", bytes)
}

func runRAGScrape(cmd *cobra.Command, args []string) error {
	if len(ragWebURLs) == 0 {
		return fmt.Errorf("no URLs provided. Use --url flag to specify URLs")
	}

	fmt.Println("🦅 Scraping web pages")
	fmt.Println("====================")

	ctx := context.Background()

	// Load embedding model
	fmt.Println("Loading embedding model...")
	modelSpecs := rag.DefaultModelSpecs()
	embedClient, err := loadModelForEmbedding(ctx, modelSpecs.EmbeddingModel)
	if err != nil {
		return fmt.Errorf("failed to load embedding model: %w", err)
	}
	defer embedClient.Unload(ctx)

	// Create embedder
	embedder, err := rag.NewEmbedder(embedClient)
	if err != nil {
		return err
	}

	// Create SQLite store
	indexDir := ragIndexDir
	if indexDir == "" {
		cwd, _ := os.Getwd()
		indexDir = filepath.Join(cwd, ".waka", "index")
	}
	sqlitePath := filepath.Join(indexDir, "index.db")
	store, err := rag.NewSQLiteStore(sqlitePath)
	if err != nil {
		return fmt.Errorf("failed to create vector store: %w", err)
	}
	defer store.Close()

	// Create indexer with web URLs
	indexer, err := rag.NewIndexer(store, embedder, rag.IndexerConfig{
		RootDir:    ".",
		WebURLs:    ragWebURLs,
		ModelSpecs: modelSpecs,
		NumWorkers: 4,
	})
	if err != nil {
		return err
	}

	// Index web pages
	fmt.Printf("\nIndexing %d URLs...\n\n", len(ragWebURLs))
	result, err := indexer.Index(ctx)
	if err != nil {
		return fmt.Errorf("indexing failed: %w", err)
	}

	fmt.Println("\n✅ Web scraping complete!")
	fmt.Printf("  Pages scraped: %d\n", len(ragWebURLs))
	fmt.Printf("  Chunks created: %d\n", result.ChunksCreated)
	if len(result.Errors) > 0 {
		fmt.Printf("  Errors: %d\n", len(result.Errors))
	}

	return nil
}
