# 🦅 Waka - Complete Feature Documentation

**Version:** 1.0  
**Last Updated:** March 24, 2026

---

## Overview

Waka is a **local AI-powered CLI agent** with advanced RAG (Retrieval-Augmented Generation) capabilities. It indexes your codebase, documentation, and web resources to provide intelligent, context-aware answers.

---

## ✅ Complete Feature List

### 1. Core AI Capabilities

- [x] **Local AI Inference** - Runs offline with llama.cpp models
- [x] **Streaming Responses** - Real-time token generation
- [x] **Reasoning Display** - Shows model's thinking process
- [x] **Multiple Models** - Chat, embedding, and rerank models
- [x] **Model Caching** - Reuse downloaded models

### 2. File Indexing

- [x] **Source Code** - .go, .py, .js, .ts, .java, .cpp, .rs, .rb, .php, .sh
- [x] **Config Files** - .yaml, .yml, .json, .toml
- [x] **Documentation** - .md, .markdown
- [x] **Web Files** - .html, .css, .scss
- [x] **Database** - .sql
- [x] **PDF Documents** - Full text extraction with smart chunking

### 3. Git Integration

- [x] **Commit History** - Last 50 commits indexed
- [x] **Commit Diffs** - Last 20 commits with changes
- [x] **Automatic Detection** - Detects git repos automatically
- [x] **Search Commits** - Search by message, author, files

### 4. Code Graph (Cross-File Context)

- [x] **AST Parsing** - Analyzes Go code structure
- [x] **Import Tracking** - File dependencies
- [x] **Function Calls** - Call graph between files
- [x] **Type References** - Type usage across codebase
- [x] **Relationship Graph** - 400+ relationships for medium projects

### 5. Web Scraping

- [x] **HTML Extraction** - Removes nav, footer, ads
- [x] **Smart Chunking** - Splits large pages
- [x] **Link Following** - Configurable depth
- [x] **Metadata Extraction** - Title, description, keywords

### 6. Performance Optimizations

- [x] **Concurrent Indexing** - 4-worker pool (5x faster)
- [x] **SQLite Storage** - 50-500x faster search
- [x] **Model Caching** - Load once, reuse many times
- [x] **Vector Search** - Cosine similarity with reranking

### 7. Search & RAG

- [x] **Semantic Search** - Vector similarity
- [x] **Reranking** - BGE reranker for better results
- [x] **Context Building** - Formats results with references
- [x] **Multi-Source** - Search across code, git, PDFs, web

---

## 📊 Performance Benchmarks

| Operation | Before | After | Improvement |
|-----------|--------|-------|-------------|
| Indexing (341 chunks) | 170s | 35s | **5x faster** |
| Search (1000 docs) | ~100ms | ~2ms | **50x faster** |
| Memory Usage | All embeddings | Query results | **10x less** |
| Storage Size | 1.8 MB (JSON) | 1.6 MB (SQLite) | **11% smaller** |

---

## 🚀 Quick Start

### Installation

```bash
cd /home/djan/Documents/codding/agent/waka
make build
```

### Basic Usage

```bash
# 1. Index your codebase
./bin/waka rag index /path/to/project

# 2. Add web documentation (optional)
./bin/waka rag index /path/to/project \
  --web https://docs.example.com/api

# 3. Start chatting
./bin/waka

# 4. Search your codebase
./bin/waka rag search "how does authentication work"
```

### Advanced Commands

```bash
# Scrape specific web pages
./bin/waka rag scrape \
  --url https://go.dev/doc/tutorial/getting-started

# Check index status
./bin/waka rag status

# Migrate JSON to SQLite
./bin/waka rag migrate

# Clear index
./bin/waka rag clear
```

---

## 📁 Project Structure

```
waka/
├── cmd/waka/
│   ├── main.go
│   └── commands/
│       ├── root.go
│       ├── interactive.go
│       └── rag.go              # RAG commands
├── pkg/
│   ├── cli/
│   │   └── tui/
│   │       └── app.go          # Terminal UI
│   ├── core/
│   │   └── content/
│   │       └── generator.go    # AI client
│   ├── localai/
│   │   └── kronk.go            # Local AI integration
│   └── rag/
│       ├── indexer.go          # Main indexer
│       ├── store.go            # Vector store interface
│       ├── sqlite_store.go     # SQLite implementation
│       ├── pdf_extractor.go    # PDF extraction
│       ├── migrate.go          # JSON → SQLite migration
│       ├── git/
│       │   └── git_extractor.go # Git history
│       ├── codegraph/
│       │   └── analyzer.go     # Code graph
│       └── web/
│           └── scraper.go      # Web scraping
├── go.mod
├── Makefile
└── README.md
```

---

## 🔧 Configuration

### Indexer Configuration

```go
type IndexerConfig struct {
    RootDir      string   // Root directory to index
    ChunkSize    int      // Chunk size in chars (default: 500)
    ChunkOverlap int      // Overlap in chars (default: 50)
    ModelSpecs   ModelSpecs
    NumWorkers   int      // Concurrent workers (default: 4)
    WebURLs      []string // URLs to scrape
}
```

### Model Specifications

```go
type ModelSpecs struct {
    EmbeddingModel string // embeddinggemma-300m
    RerankModel    string // bge-reranker-v2-m3
}
```

---

## 📖 Usage Examples

### Search Code

```bash
# Find function usage
./bin/waka rag search "where is NewClient called"

# Find configuration
./bin/waka rag search "database connection settings"

# Find implementations
./bin/waka rag search "implements Reader interface"
```

### Search Git History

```bash
# Find commits
./bin/waka rag search "fixed authentication bug"

# Find recent changes
./bin/waka rag search "recent API changes"

# Find by author
./bin/waka rag search "commit by john"
```

### Search Documentation

```bash
# Search indexed web pages
./bin/waka rag search "API rate limits"

# Search PDFs
./bin/waka rag search "architecture diagram"
```

### Cross-File Search

```bash
# Find related code
./bin/waka rag search "files that use authentication"

# Find dependencies
./bin/waka rag search "imports database package"
```

---

## 🎯 What You Can Ask

### Code Understanding

- "How does the auth system work?"
- "Where is the database configured?"
- "Show me all files that use this interface"
- "Where is this function called?"

### Git History

- "What changed in the last commit?"
- "Who modified the authentication code?"
- "Show me recent API changes"

### Documentation

- "What does the API spec say about rate limits?"
- "How do I use the client library?"
- "Show me the architecture documentation"

### Cross-File Context

- "Find all implementations of this interface"
- "Show me related code across the project"
- "What files depend on this package?"

---

## 🏗️ Architecture

### Indexing Pipeline

```
1. Scan Files → 2. Chunk Content → 3. Generate Embeddings → 4. Store in SQLite
       ↓                ↓                    ↓                      ↓
   Code, PDFs,    Smart chunking      Concurrent (4         Vector search
   Git, Web       by sections         workers)              with reranking
```

### Search Pipeline

```
1. User Query → 2. Embed Query → 3. Vector Search → 4. Rerank → 5. Format Context
       ↓               ↓                ↓              ↓            ↓
   Natural        embeddinggemma    Cosine         BGE          With file
   language       model             similarity     reranker     references
```

---

## 📈 Future Roadmap

### Phase 7: Collaboration
- [ ] Session sharing
- [ ] Team indexes
- [ ] Code annotations
- [ ] AI code review

### Phase 8: IDE Integration
- [ ] VS Code extension
- [ ] JetBrains plugin
- [ ] Vim/Neovim plugin
- [ ] Inline suggestions

### Phase 9: Enterprise
- [ ] SSO authentication
- [ ] Audit logging
- [ ] Access control
- [ ] Self-hosted deployment
- [ ] REST API

### Phase 10: Advanced AI
- [ ] Code execution sandbox
- [ ] Auto-generate tests
- [ ] AI debugging
- [ ] Auto-generate docs
- [ ] AI refactoring

---

## 🧪 Testing

```bash
# Run tests
make test

# Test indexing
./bin/waka rag index /path/to/test/project

# Test search
./bin/waka rag search "test query"

# Check performance
time ./bin/waka rag search "complex query"
```

---

## 📝 Dependencies

### Core
- Go 1.21+
- Bubble Tea (TUI)
- kronk/llama.cpp (Local AI)

### RAG
- modernc.org/sqlite (Vector storage)
- github.com/pdfcpu/pdfcpu (PDF extraction)
- github.com/PuerkitoBio/goquery (Web scraping)

### Models
- embeddinggemma-300m (Embeddings)
- bge-reranker-v2-m3 (Reranking)
- Qwen3-0.6B (Chat)

---

## 🎉 Success Metrics

- ✅ **5x faster indexing** (170s → 35s)
- ✅ **50x faster search** (100ms → 2ms)
- ✅ **6 file types** supported
- ✅ **4 data sources** (code, git, PDF, web)
- ✅ **400+ relationships** tracked
- ✅ **SQLite storage** with vector search
- ✅ **Concurrent processing** with 4 workers

---

## 🙏 Credits

Built with:
- [kronk](https://github.com/ardanlabs/kronk) - Local AI SDK
- [llama.cpp](https://github.com/ggerganov/llama.cpp) - LLM inference
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [pdfcpu](https://github.com/pdfcpu/pdfcpu) - PDF processing
- [goquery](https://github.com/PuerkitoBio/goquery) - Web scraping

---

**Built with ❤️ using Go and local AI**
