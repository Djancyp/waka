package codegraph

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CodeGraph represents relationships between code files
type CodeGraph struct {
	Files       map[string]*CodeFile
	Packages    map[string]*Package
	Relationships []*Relationship
}

// CodeFile represents a single code file
type CodeFile struct {
	Path        string
	Package     string
	Imports     []string
	Functions   []*Function
	Types       []*Type
	Calls       []*Call
	References  []*Reference
}

// Package represents a Go package
type Package struct {
	Name  string
	Path  string
	Files []string
}

// Function represents a function declaration
type Function struct {
	Name       string
	Receiver   string
	Params     []string
	Returns    []string
	IsExported bool
	Calls      []string
}

// Type represents a type declaration (struct, interface, etc.)
type Type struct {
	Name       string
	Kind       string // struct, interface, type alias
	Fields     []string
	Methods    []string
	IsExported bool
}

// Call represents a function call
type Call struct {
	Caller     string
	Callee     string
	Package    string
	LineNumber int
}

// Reference represents a type or variable reference
type Reference struct {
	From       string
	To         string
	Kind       string // import, type, function, variable
	LineNumber int
}

// Relationship represents a relationship between files
type Relationship struct {
	From       string
	To         string
	Type       string // imports, calls, implements, embeds
	Details    string
}

// CodeAnalyzer analyzes Go code to build a code graph
type CodeAnalyzer struct {
	rootDir string
	fset    *token.FileSet
}

// NewCodeAnalyzer creates a new code analyzer
func NewCodeAnalyzer(rootDir string) *CodeAnalyzer {
	return &CodeAnalyzer{
		rootDir: rootDir,
		fset:    token.NewFileSet(),
	}
}

// Analyze analyzes all Go files in the root directory
func (a *CodeAnalyzer) Analyze(ctx context.Context) (*CodeGraph, error) {
	graph := &CodeGraph{
		Files:    make(map[string]*CodeFile),
		Packages: make(map[string]*Package),
		Relationships: make([]*Relationship, 0),
	}

	// Find all Go files
	goFiles, err := a.findGoFiles(ctx)
	if err != nil {
		return nil, err
	}

	// Parse each file
	for _, filePath := range goFiles {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		codeFile, err := a.parseFile(filePath)
		if err != nil {
			continue // Skip files that can't be parsed
		}

		graph.Files[filePath] = codeFile

		// Track package
		pkgPath := codeFile.Package
		if _, exists := graph.Packages[pkgPath]; !exists {
			graph.Packages[pkgPath] = &Package{
				Name:  pkgPath,
				Path:  filepath.Dir(filePath),
				Files: make([]string, 0),
			}
		}
		graph.Packages[pkgPath].Files = append(graph.Packages[pkgPath].Files, filePath)
	}

	// Build relationships
	a.buildRelationships(graph)

	return graph, nil
}

// findGoFiles finds all Go files in the root directory
func (a *CodeAnalyzer) findGoFiles(ctx context.Context) ([]string, error) {
	files := make([]string, 0)

	err := filepath.WalkDir(a.rootDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // Skip inaccessible directories
		}

		if d.IsDir() {
			name := d.Name()
			// Skip common non-code directories
			if name == "vendor" || name == "node_modules" || 
				name == ".git" || name == "testdata" ||
				strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}

		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}

		return nil
	})

	return files, err
}

// parseFile parses a single Go file
func (a *CodeAnalyzer) parseFile(filePath string) (*CodeFile, error) {
	// Read file
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	// Parse AST
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, content, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	codeFile := &CodeFile{
		Path:       filePath,
		Package:    file.Name.Name,
		Imports:    make([]string, 0),
		Functions:  make([]*Function, 0),
		Types:      make([]*Type, 0),
		Calls:      make([]*Call, 0),
		References: make([]*Reference, 0),
	}

	// Extract imports
	for _, imp := range file.Imports {
		importPath := strings.Trim(imp.Path.Value, "\"")
		codeFile.Imports = append(codeFile.Imports, importPath)
	}

	// Extract declarations
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			fn := a.extractFunction(d)
			codeFile.Functions = append(codeFile.Functions, fn)
			
			// Extract function calls
			calls := a.extractCalls(d, filePath, fset)
			codeFile.Calls = append(codeFile.Calls, calls...)
			
		case *ast.GenDecl:
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						typ := a.extractType(ts, d)
						codeFile.Types = append(codeFile.Types, typ)
					}
				}
			}
		}
	}

	return codeFile, nil
}

// extractFunction extracts function information
func (a *CodeAnalyzer) extractFunction(fn *ast.FuncDecl) *Function {
	function := &Function{
		Name:       fn.Name.Name,
		IsExported: fn.Name.IsExported(),
		Calls:      make([]string, 0),
	}

	// Extract receiver
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		recv := fn.Recv.List[0]
		if ident, ok := recv.Type.(*ast.Ident); ok {
			function.Receiver = ident.Name
		} else if star, ok := recv.Type.(*ast.StarExpr); ok {
			if ident, ok := star.X.(*ast.Ident); ok {
				function.Receiver = ident.Name
			}
		}
	}

	// Extract parameters
	if fn.Type.Params != nil {
		for _, field := range fn.Type.Params.List {
			for _, name := range field.Names {
				function.Params = append(function.Params, name.Name)
			}
		}
	}

	// Extract return types
	if fn.Type.Results != nil {
		for _, field := range fn.Type.Results.List {
			if ident, ok := field.Type.(*ast.Ident); ok {
				function.Returns = append(function.Returns, ident.Name)
			}
		}
	}

	return function
}

// extractType extracts type information
func (a *CodeAnalyzer) extractType(ts *ast.TypeSpec, decl *ast.GenDecl) *Type {
	typ := &Type{
		Name:       ts.Name.Name,
		IsExported: ts.Name.IsExported(),
		Fields:     make([]string, 0),
		Methods:    make([]string, 0),
	}

	// Determine type kind
	switch t := ts.Type.(type) {
	case *ast.StructType:
		typ.Kind = "struct"
		// Extract fields
		if t.Fields != nil {
			for _, field := range t.Fields.List {
				for _, name := range field.Names {
					typ.Fields = append(typ.Fields, name.Name)
				}
			}
		}
		
	case *ast.InterfaceType:
		typ.Kind = "interface"
		// Extract methods
		if t.Methods != nil {
			for _, field := range t.Methods.List {
				if ident, ok := field.Type.(*ast.Ident); ok {
					typ.Methods = append(typ.Methods, ident.Name)
				}
			}
		}
		
	case *ast.Ident:
		typ.Kind = "type alias"
		typ.Fields = append(typ.Fields, t.Name)
	}

	return typ
}

// extractCalls extracts function calls from a function body
func (a *CodeAnalyzer) extractCalls(fn *ast.FuncDecl, filePath string, fset *token.FileSet) []*Call {
	calls := make([]*Call, 0)

	if fn.Body == nil {
		return calls
	}

	caller := fn.Name.Name
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		if ident, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
			caller = ident.Name + "." + fn.Name.Name
		}
	}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			callee := a.getCallName(call)
			if callee != "" {
				line := fset.Position(call.Pos()).Line
				calls = append(calls, &Call{
					Caller:     caller,
					Callee:     callee,
					LineNumber: line,
				})
			}
		}
		return true
	})

	return calls
}

// getCallName gets the name of a called function
func (a *CodeAnalyzer) getCallName(call *ast.CallExpr) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		if ident, ok := fun.X.(*ast.Ident); ok {
			return ident.Name + "." + fun.Sel.Name
		}
	}
	return ""
}

// buildRelationships builds relationships between files
func (a *CodeAnalyzer) buildRelationships(graph *CodeGraph) {
	// Build import relationships
	for filePath, codeFile := range graph.Files {
		for _, imp := range codeFile.Imports {
			// Find files that import this package
			for otherPath := range graph.Files {
				if otherPath == filePath {
					continue
				}
				
				// Check if other file is in the imported package
				if strings.Contains(otherPath, imp) {
					graph.Relationships = append(graph.Relationships, &Relationship{
						From:    filePath,
						To:      otherPath,
						Type:    "imports",
						Details: imp,
					})
				}
			}
		}
	}

	// Build call relationships
	for filePath, codeFile := range graph.Files {
		for _, call := range codeFile.Calls {
			// Find the called function in other files
			for otherPath, otherFile := range graph.Files {
				if otherPath == filePath {
					continue
				}
				
				for _, fn := range otherFile.Functions {
					fnName := fn.Name
					if fn.Receiver != "" {
						fnName = fn.Receiver + "." + fn.Name
					}
					
					if fnName == call.Callee || strings.HasSuffix(call.Callee, "."+fn.Name) {
						graph.Relationships = append(graph.Relationships, &Relationship{
							From:    filePath,
							To:      otherPath,
							Type:    "calls",
							Details: fmt.Sprintf("%s calls %s", call.Caller, fnName),
						})
					}
				}
			}
		}
	}
}

// ChunkGraph chunks the code graph for indexing
func (g *CodeGraph) ChunkGraph() []*Document {
	documents := make([]*Document, 0)
	chunkIndex := 0

	// Create chunks for relationships
	for _, rel := range g.Relationships {
		doc := &Document{
			ID:      generateID(fmt.Sprintf("rel:%s:%s:%d", rel.From, rel.To, chunkIndex)),
			Content: formatRelationship(rel),
			Metadata: DocumentMetadata{
				FilePath:   "codegraph:relationships",
				IndexedAt:  time.Now(),
				ChunkIndex: chunkIndex,
			},
		}
		documents = append(documents, doc)
		chunkIndex++
	}

	// Create chunks for packages
	for pkgPath, pkg := range g.Packages {
		doc := &Document{
			ID:      generateID(fmt.Sprintf("pkg:%s", pkgPath)),
			Content: formatPackage(pkg),
			Metadata: DocumentMetadata{
				FilePath:   fmt.Sprintf("codegraph:package:%s", pkgPath),
				IndexedAt:  time.Now(),
				ChunkIndex: chunkIndex,
			},
		}
		documents = append(documents, doc)
		chunkIndex++
	}

	return documents
}

// formatRelationship formats a relationship for indexing
func formatRelationship(rel *Relationship) string {
	var content strings.Builder
	content.WriteString(fmt.Sprintf("Code Relationship: %s\n", rel.Type))
	content.WriteString(fmt.Sprintf("From: %s\n", rel.From))
	content.WriteString(fmt.Sprintf("To: %s\n", rel.To))
	content.WriteString(fmt.Sprintf("Details: %s\n", rel.Details))
	return content.String()
}

// formatPackage formats a package for indexing
func formatPackage(pkg *Package) string {
	var content strings.Builder
	content.WriteString(fmt.Sprintf("Package: %s\n", pkg.Name))
	content.WriteString(fmt.Sprintf("Path: %s\n", pkg.Path))
	content.WriteString(fmt.Sprintf("Files: %d\n\n", len(pkg.Files)))
	
	for _, file := range pkg.Files {
		content.WriteString(fmt.Sprintf("  - %s\n", file))
	}
	
	return content.String()
}

// generateID generates a unique ID for a document
func generateID(content string) string {
	hash := sha256.Sum256([]byte(content))
	return hex.EncodeToString(hash[:8])
}

// Document represents a document for indexing
type Document struct {
	ID       string
	Content  string
	Metadata DocumentMetadata
}

// DocumentMetadata holds document metadata
type DocumentMetadata struct {
	FilePath   string
	IndexedAt  time.Time
	ChunkIndex int
}
