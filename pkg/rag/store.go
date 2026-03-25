package rag

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store is the interface for vector storage backends
type Store interface {
	Add(doc *Document) error
	AddBatch(docs []*Document) error
	Get(id string) (*Document, bool)
	GetAll() []*Document
	Delete(id string)
	Count() int
	Clear() error
	Save() error
	Load() error
	Search(query *SearchQuery) ([]*SearchResult, error)
}

// VectorStore stores document embeddings
type VectorStore struct {
	mu        sync.RWMutex
	documents map[string]*Document
	indexDir  string
	dirty     bool
}

// NewVectorStore creates a new vector store
func NewVectorStore(indexDir string) (*VectorStore, error) {
	store := &VectorStore{
		documents: make(map[string]*Document),
		indexDir:  indexDir,
	}

	// Create index directory
	if err := os.MkdirAll(indexDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create index directory: %w", err)
	}

	// Try to load existing index
	if err := store.Load(); err != nil {
		// Index doesn't exist yet, that's ok
		if !os.IsNotExist(err) {
			return nil, err
		}
	}

	return store, nil
}

// Add adds a document to the store
func (s *VectorStore) Add(doc *Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.documents[doc.ID] = doc
	s.dirty = true
	return nil
}

// AddBatch adds multiple documents
func (s *VectorStore) AddBatch(docs []*Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, doc := range docs {
		s.documents[doc.ID] = doc
	}
	s.dirty = true
	return nil
}

// Get retrieves a document by ID
func (s *VectorStore) Get(id string) (*Document, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	doc, ok := s.documents[id]
	return doc, ok
}

// GetAll returns all documents
func (s *VectorStore) GetAll() []*Document {
	s.mu.RLock()
	defer s.mu.RUnlock()

	docs := make([]*Document, 0, len(s.documents))
	for _, doc := range s.documents {
		docs = append(docs, doc)
	}
	return docs
}

// Count returns the number of documents
func (s *VectorStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.documents)
}

// Delete removes a document
func (s *VectorStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.documents, id)
	s.dirty = true
}

// Clear removes all documents
func (s *VectorStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.documents = make(map[string]*Document)
	s.dirty = true
	return nil
}

// Save persists the index to disk
func (s *VectorStore) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.dirty {
		return nil
	}

	indexFile := filepath.Join(s.indexDir, "index.json")

	// Convert to serializable format
	data := make(map[string]*serializableDocument, len(s.documents))
	for id, doc := range s.documents {
		data[id] = &serializableDocument{
			ID:        doc.ID,
			Content:   doc.Content,
			Vector:    doc.Embedding.Vector,
			Dimension: doc.Embedding.Dimension,
			Metadata:  doc.Metadata,
		}
	}

	// Marshal to JSON
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal index: %w", err)
	}

	// Write to file
	if err := os.WriteFile(indexFile, jsonData, 0644); err != nil {
		return fmt.Errorf("failed to write index: %w", err)
	}

	s.dirty = false
	return nil
}

// Load loads the index from disk
func (s *VectorStore) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	indexFile := filepath.Join(s.indexDir, "index.json")

	// Read file
	jsonData, err := os.ReadFile(indexFile)
	if err != nil {
		return err
	}

	// Unmarshal JSON
	var data map[string]*serializableDocument
	if err := json.Unmarshal(jsonData, &data); err != nil {
		return fmt.Errorf("failed to unmarshal index: %w", err)
	}

	// Convert back to documents
	s.documents = make(map[string]*Document, len(data))
	for id, doc := range data {
		s.documents[id] = &Document{
			ID:      id,
			Content: doc.Content,
			Embedding: &Embedding{
				Vector:    doc.Vector,
				Dimension: doc.Dimension,
			},
			Metadata: doc.Metadata,
		}
	}

	s.dirty = false
	return nil
}

// serializableDocument is used for JSON serialization
type serializableDocument struct {
	ID        string             `json:"id"`
	Content   string             `json:"content"`
	Vector    []float32          `json:"vector"`
	Dimension int                `json:"dimension"`
	Metadata  DocumentMetadata   `json:"metadata"`
}

// SearchQuery represents a search query
type SearchQuery struct {
	Embedding *Embedding
	TopK      int
}

// SearchResult represents a search result
type SearchResult struct {
	Document   *Document
	Similarity float32
	Rank       int
}

// Search performs similarity search
func (s *VectorStore) Search(query *SearchQuery) ([]*SearchResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if query.Embedding == nil {
		return nil, fmt.Errorf("query embedding is required")
	}

	if query.TopK <= 0 {
		query.TopK = 10
	}

	// Calculate similarities
	type scoredDoc struct {
		doc    *Document
		score  float32
	}

	scored := make([]scoredDoc, 0, len(s.documents))
	for _, doc := range s.documents {
		if doc.Embedding == nil {
			continue
		}

		sim := Similarity(query.Embedding.Vector, doc.Embedding.Vector)
		if sim > 0 {
			scored = append(scored, scoredDoc{doc: doc, score: sim})
		}
	}

	// Sort by similarity (descending)
	for i := 0; i < len(scored)-1; i++ {
		for j := i + 1; j < len(scored); j++ {
			if scored[j].score > scored[i].score {
				scored[i], scored[j] = scored[j], scored[i]
			}
		}
	}

	// Take top K
	if len(scored) > query.TopK {
		scored = scored[:query.TopK]
	}

	// Convert to results
	results := make([]*SearchResult, len(scored))
	for i, sd := range scored {
		results[i] = &SearchResult{
			Document:   sd.doc,
			Similarity: sd.score,
			Rank:       i + 1,
		}
	}

	return results, nil
}
