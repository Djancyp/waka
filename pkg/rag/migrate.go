package rag

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// MigrateJSONToSQLite migrates a JSON index to SQLite
func MigrateJSONToSQLite(jsonDir, sqlitePath string) (*MigrationResult, error) {
	result := &MigrationResult{}

	// Check if JSON index exists
	jsonFile := filepath.Join(jsonDir, "index.json")
	if _, err := os.Stat(jsonFile); os.IsNotExist(err) {
		return nil, fmt.Errorf("JSON index not found: %s", jsonFile)
	}

	// Load JSON index
	jsonData, err := os.ReadFile(jsonFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read JSON index: %w", err)
	}

	var jsonDocs map[string]*serializableDocument
	if err := json.Unmarshal(jsonData, &jsonDocs); err != nil {
		return nil, fmt.Errorf("failed to parse JSON index: %w", err)
	}

	result.DocumentsFound = len(jsonDocs)

	// Create SQLite store
	store, err := NewSQLiteStore(sqlitePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create SQLite store: %w", err)
	}
	defer store.Close()

	// Convert and migrate documents
	docs := make([]*Document, 0, len(jsonDocs))
	for id, jdoc := range jsonDocs {
		doc := &Document{
			ID:      id,
			Content: jdoc.Content,
			Embedding: &Embedding{
				Vector:    jdoc.Vector,
				Dimension: jdoc.Dimension,
			},
			Metadata: jdoc.Metadata,
		}
		docs = append(docs, doc)
	}

	// Batch insert
	if err := store.AddBatch(docs); err != nil {
		return nil, fmt.Errorf("failed to insert documents: %w", err)
	}

	result.DocumentsMigrated = len(docs)
	result.Success = true

	return result, nil
}

// MigrationResult holds migration statistics
type MigrationResult struct {
	DocumentsFound    int
	DocumentsMigrated int
	Success           bool
}
