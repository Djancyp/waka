package rag

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore stores document embeddings in SQLite with vector search
type SQLiteStore struct {
	db     *sql.DB
	dbPath string
	mu     sync.RWMutex
}

// NewSQLiteStore creates a new SQLite vector store
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	store := &SQLiteStore{
		dbPath: dbPath,
	}

	// Create directory if needed
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}

	// Open database
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	store.db = db

	// Initialize schema
	if err := store.initSchema(); err != nil {
		db.Close()
		return nil, err
	}

	return store, nil
}

// initSchema creates the database schema
func (s *SQLiteStore) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS documents (
		id TEXT PRIMARY KEY,
		content TEXT NOT NULL,
		file_path TEXT,
		line_start INTEGER,
		line_end INTEGER,
		chunk_index INTEGER,
		indexed_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS embeddings (
		doc_id TEXT PRIMARY KEY,
		vector BLOB NOT NULL,
		dimension INTEGER NOT NULL,
		FOREIGN KEY (doc_id) REFERENCES documents(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_documents_file_path ON documents(file_path);
	`

	_, err := s.db.Exec(schema)
	return err
}

// Add adds a document to the store
func (s *SQLiteStore) Add(doc *Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Insert document
	_, err = tx.Exec(`
		INSERT OR REPLACE INTO documents (id, content, file_path, line_start, line_end, chunk_index, indexed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, doc.ID, doc.Content, doc.Metadata.FilePath, doc.Metadata.LineStart,
		doc.Metadata.LineEnd, doc.Metadata.ChunkIndex, time.Now())

	if err != nil {
		return err
	}

	// Insert embedding
	if doc.Embedding != nil {
		vectorBytes := serializeVector(doc.Embedding.Vector)
		_, err = tx.Exec(`
			INSERT OR REPLACE INTO embeddings (doc_id, vector, dimension)
			VALUES (?, ?, ?)
		`, doc.ID, vectorBytes, doc.Embedding.Dimension)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// AddBatch adds multiple documents in a single transaction
func (s *SQLiteStore) AddBatch(docs []*Document) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	docStmt, err := tx.Prepare(`
		INSERT OR REPLACE INTO documents (id, content, file_path, line_start, line_end, chunk_index, indexed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer docStmt.Close()

	embedStmt, err := tx.Prepare(`
		INSERT OR REPLACE INTO embeddings (doc_id, vector, dimension)
		VALUES (?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer embedStmt.Close()

	for _, doc := range docs {
		_, err = docStmt.Exec(doc.ID, doc.Content, doc.Metadata.FilePath,
			doc.Metadata.LineStart, doc.Metadata.LineEnd, doc.Metadata.ChunkIndex, time.Now())
		if err != nil {
			return err
		}

		if doc.Embedding != nil {
			vectorBytes := serializeVector(doc.Embedding.Vector)
			_, err = embedStmt.Exec(doc.ID, vectorBytes, doc.Embedding.Dimension)
			if err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// Search performs vector similarity search
func (s *SQLiteStore) Search(query *SearchQuery) ([]*SearchResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if query.Embedding == nil {
		return nil, fmt.Errorf("query embedding is required")
	}

	topK := query.TopK
	if topK <= 0 {
		topK = 10
	}

	// Get all embeddings and calculate similarity in Go
	rows, err := s.db.Query(`
		SELECT d.id, d.content, d.file_path, d.line_start, d.line_end, d.chunk_index, e.vector, e.dimension
		FROM embeddings e
		JOIN documents d ON e.doc_id = d.id
	`)
	if err != nil {
		return nil, fmt.Errorf("search failed: %w", err)
	}
	defer rows.Close()

	type scoredDoc struct {
		doc        *Document
		similarity float32
	}

	scored := make([]scoredDoc, 0)
	for rows.Next() {
		var doc Document
		var filePath sql.NullString
		var lineStart, lineEnd, chunkIndex sql.NullInt64
		var vectorBytes []byte
		var dimension int

		err := rows.Scan(&doc.ID, &doc.Content, &filePath, &lineStart, &lineEnd, &chunkIndex, &vectorBytes, &dimension)
		if err != nil {
			return nil, err
		}

		doc.Metadata.FilePath = filePath.String
		if lineStart.Valid {
			doc.Metadata.LineStart = int(lineStart.Int64)
		}
		if lineEnd.Valid {
			doc.Metadata.LineEnd = int(lineEnd.Int64)
		}
		if chunkIndex.Valid {
			doc.Metadata.ChunkIndex = int(chunkIndex.Int64)
		}

		// Deserialize vector and calculate similarity
		vector := deserializeVector(vectorBytes, dimension)
		similarity := cosineSimilarity(query.Embedding.Vector, vector)
		
		if similarity > 0 {
			scored = append(scored, scoredDoc{
				doc:        &doc,
				similarity: similarity,
			})
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Sort by similarity (descending)
	for i := 0; i < len(scored)-1; i++ {
		for j := i + 1; j < len(scored); j++ {
			if scored[j].similarity > scored[i].similarity {
				scored[i], scored[j] = scored[j], scored[i]
			}
		}
	}

	// Take top K
	if len(scored) > topK {
		scored = scored[:topK]
	}

	// Convert to results
	results := make([]*SearchResult, len(scored))
	for i, sd := range scored {
		results[i] = &SearchResult{
			Document:   sd.doc,
			Similarity: sd.similarity,
			Rank:       i + 1,
		}
	}

	return results, nil
}

// deserializeVector converts bytes back to float32 slice
func deserializeVector(bytes []byte, dimension int) []float32 {
	vector := make([]float32, dimension)
	for i := 0; i < dimension && i*4+4 <= len(bytes); i++ {
		vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(bytes[i*4:]))
	}
	return vector
}

// cosineSimilarity calculates cosine similarity between two vectors
func cosineSimilarity(a, b []float32) float32 {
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

	return dotProduct / (float32(math.Sqrt(float64(normA))) * float32(math.Sqrt(float64(normB))))
}

// Count returns the number of documents
func (s *SQLiteStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM documents").Scan(&count)
	if err != nil {
		return 0
	}
	return count
}

// Clear removes all documents
func (s *SQLiteStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM documents")
	return err
}

// Close closes the database connection
func (s *SQLiteStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// Save is a no-op for SQLite (auto-saves)
func (s *SQLiteStore) Save() error {
	return nil
}

// Load is a no-op for SQLite (auto-loads)
func (s *SQLiteStore) Load() error {
	return nil
}

// GetAll returns all documents
func (s *SQLiteStore) GetAll() []*Document {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`
		SELECT d.id, d.content, d.file_path, d.line_start, d.line_end, d.chunk_index, e.vector, e.dimension
		FROM embeddings e
		JOIN documents d ON e.doc_id = d.id
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	docs := make([]*Document, 0)
	for rows.Next() {
		var doc Document
		var filePath sql.NullString
		var lineStart, lineEnd, chunkIndex sql.NullInt64
		var vectorBytes []byte
		var dimension int

		err := rows.Scan(&doc.ID, &doc.Content, &filePath, &lineStart, &lineEnd, &chunkIndex, &vectorBytes, &dimension)
		if err != nil {
			continue
		}

		doc.Metadata.FilePath = filePath.String
		if lineStart.Valid {
			doc.Metadata.LineStart = int(lineStart.Int64)
		}
		if lineEnd.Valid {
			doc.Metadata.LineEnd = int(lineEnd.Int64)
		}
		if chunkIndex.Valid {
			doc.Metadata.ChunkIndex = int(chunkIndex.Int64)
		}
		doc.Embedding = &Embedding{
			Vector:    deserializeVector(vectorBytes, dimension),
			Dimension: dimension,
		}
		docs = append(docs, &doc)
	}

	return docs
}

// Get retrieves a document by ID
func (s *SQLiteStore) Get(id string) (*Document, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRow(`
		SELECT d.id, d.content, d.file_path, d.line_start, d.line_end, d.chunk_index, e.vector, e.dimension
		FROM embeddings e
		JOIN documents d ON e.doc_id = d.id
		WHERE d.id = ?
	`, id)

	var doc Document
	var filePath sql.NullString
	var lineStart, lineEnd, chunkIndex sql.NullInt64
	var vectorBytes []byte
	var dimension int

	err := row.Scan(&doc.ID, &doc.Content, &filePath, &lineStart, &lineEnd, &chunkIndex, &vectorBytes, &dimension)
	if err != nil {
		return nil, false
	}

	doc.Metadata.FilePath = filePath.String
	if lineStart.Valid {
		doc.Metadata.LineStart = int(lineStart.Int64)
	}
	if lineEnd.Valid {
		doc.Metadata.LineEnd = int(lineEnd.Int64)
	}
	if chunkIndex.Valid {
		doc.Metadata.ChunkIndex = int(chunkIndex.Int64)
	}
	doc.Embedding = &Embedding{
		Vector:    deserializeVector(vectorBytes, dimension),
		Dimension: dimension,
	}

	return &doc, true
}

// Delete removes a document
func (s *SQLiteStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.db.Exec("DELETE FROM documents WHERE id = ?", id)
}

// serializeVector converts a float32 slice to bytes for storage
func serializeVector(vector []float32) []byte {
	bytes := make([]byte, len(vector)*4)
	for i, f := range vector {
		binary.LittleEndian.PutUint32(bytes[i*4:], math.Float32bits(f))
	}
	return bytes
}
