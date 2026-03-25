package localai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ardanlabs/kronk/sdk/kronk/model"
)

// Tool represents an executable tool
type Tool interface {
	Name() string
	Description() string
	Schema() model.D
	Execute(ctx context.Context, args map[string]any) (string, error)
}

// ToolRegistry manages available tools
type ToolRegistry struct {
	tools map[string]Tool
}

// NewToolRegistry creates a new tool registry
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools: make(map[string]Tool),
	}
}

// Register adds a tool to the registry
func (r *ToolRegistry) Register(tool Tool) {
	r.tools[tool.Name()] = tool
}

// Get retrieves a tool by name
func (r *ToolRegistry) Get(name string) (Tool, bool) {
	tool, ok := r.tools[name]
	return tool, ok
}

// GetAllDocuments returns all tool definitions for the model
func (r *ToolRegistry) GetAllDocuments() []model.D {
	docs := make([]model.D, 0, len(r.tools))
	for _, tool := range r.tools {
		docs = append(docs, model.D{
			"type": "function",
			"function": model.D{
				"name":        tool.Name(),
				"description": tool.Description(),
				"parameters":  tool.Schema(),
			},
		})
	}
	return docs
}

// Execute runs a tool with the given arguments
func (r *ToolRegistry) Execute(ctx context.Context, name string, args map[string]any) (string, error) {
	tool, ok := r.tools[name]
	if !ok {
		return "", fmt.Errorf("tool not found: %s", name)
	}
	return tool.Execute(ctx, args)
}

// ReadFileTool reads file contents
type ReadFileTool struct {
	WorkspaceRoot string
}

func (t *ReadFileTool) Name() string {
	return "read_file"
}

func (t *ReadFileTool) Description() string {
	return "Read the contents of a file at the specified path"
}

func (t *ReadFileTool) Schema() model.D {
	return model.D{
		"type": "object",
		"properties": model.D{
			"path": model.D{
				"type":        "string",
				"description": "The path of the file to read (relative or absolute)",
			},
		},
		"required": []string{"path"},
	}
}

func (t *ReadFileTool) Execute(ctx context.Context, args map[string]any) (string, error) {
	path, ok := args["path"].(string)
	if !ok {
		return "", fmt.Errorf("path must be a string")
	}

	// Resolve path
	if !filepath.IsAbs(path) {
		if t.WorkspaceRoot != "" {
			path = filepath.Join(t.WorkspaceRoot, path)
		}
	}

	// Security: ensure path is within workspace if workspace is set
	if t.WorkspaceRoot != "" {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		absRoot, _ := filepath.Abs(t.WorkspaceRoot)
		if !strings.HasPrefix(absPath, absRoot) {
			return "", fmt.Errorf("path must be within workspace: %s", t.WorkspaceRoot)
		}
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read file: %w", err)
	}

	return string(content), nil
}

// WriteFileTool writes content to a file
type WriteFileTool struct {
	WorkspaceRoot string
}

func (t *WriteFileTool) Name() string {
	return "write_file"
}

func (t *WriteFileTool) Description() string {
	return "Write content to a file at the specified path"
}

func (t *WriteFileTool) Schema() model.D {
	return model.D{
		"type": "object",
		"properties": model.D{
			"path": model.D{
				"type":        "string",
				"description": "The path of the file to write",
			},
			"content": model.D{
				"type":        "string",
				"description": "The content to write to the file",
			},
		},
		"required": []string{"path", "content"},
	}
}

func (t *WriteFileTool) Execute(ctx context.Context, args map[string]any) (string, error) {
	path, ok := args["path"].(string)
	if !ok {
		return "", fmt.Errorf("path must be a string")
	}

	content, ok := args["content"].(string)
	if !ok {
		return "", fmt.Errorf("content must be a string")
	}

	// Resolve path
	if !filepath.IsAbs(path) {
		if t.WorkspaceRoot != "" {
			path = filepath.Join(t.WorkspaceRoot, path)
		}
	}

	// Create directory if it doesn't exist
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create directory: %w", err)
	}

	// Write file
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}

	return fmt.Sprintf("Successfully wrote to %s", path), nil
}

// ShellTool executes shell commands
type ShellTool struct {
	WorkspaceRoot string
	Sandboxed     bool
}

func (t *ShellTool) Name() string {
	return "run_shell_command"
}

func (t *ShellTool) Description() string {
	return "Execute a shell command"
}

func (t *ShellTool) Schema() model.D {
	return model.D{
		"type": "object",
		"properties": model.D{
			"command": model.D{
				"type":        "string",
				"description": "The shell command to execute",
			},
			"cwd": model.D{
				"type":        "string",
				"description": "Working directory for the command",
			},
		},
		"required": []string{"command"},
	}
}

func (t *ShellTool) Execute(ctx context.Context, args map[string]any) (string, error) {
	command, ok := args["command"].(string)
	if !ok {
		return "", fmt.Errorf("command must be a string")
	}

	cwd, _ := args["cwd"].(string)

	// Execute command
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	if cwd != "" {
		cmd.Dir = cwd
	} else if t.WorkspaceRoot != "" {
		cmd.Dir = t.WorkspaceRoot
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("command failed: %w", err)
	}

	return string(output), nil
}

// ListDirTool lists directory contents
type ListDirTool struct{}

func (t *ListDirTool) Name() string {
	return "list_directory"
}

func (t *ListDirTool) Description() string {
	return "List the contents of a directory"
}

func (t *ListDirTool) Schema() model.D {
	return model.D{
		"type": "object",
		"properties": model.D{
			"path": model.D{
				"type":        "string",
				"description": "The directory path to list",
			},
		},
		"required": []string{"path"},
	}
}

func (t *ListDirTool) Execute(ctx context.Context, args map[string]any) (string, error) {
	path, ok := args["path"].(string)
	if !ok {
		return "", fmt.Errorf("path must be a string")
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return "", fmt.Errorf("failed to list directory: %w", err)
	}

	var result strings.Builder
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		result.WriteString(fmt.Sprintf("%s %s\n", info.Mode(), entry.Name()))
	}

	return result.String(), nil
}

// RegisterBuiltinTools registers all built-in tools
func RegisterBuiltinTools(registry *ToolRegistry, workspaceRoot string) {
	registry.Register(&ReadFileTool{WorkspaceRoot: workspaceRoot})
	registry.Register(&WriteFileTool{WorkspaceRoot: workspaceRoot})
	registry.Register(&ShellTool{WorkspaceRoot: workspaceRoot, Sandboxed: false})
	registry.Register(&ListDirTool{})
}

// FormatToolResult formats a tool execution result
func FormatToolResult(success bool, data any) model.D {
	info := struct {
		Status string `json:"status"`
		Data   any    `json:"data,omitempty"`
		Error  string `json:"error,omitempty"`
	}{
		Status: "success",
		Data:   data,
	}

	if !success {
		info.Status = "error"
		if err, ok := data.(error); ok {
			info.Error = err.Error()
		} else if errStr, ok := data.(string); ok {
			info.Error = errStr
		}
	}

	content, _ := json.Marshal(info)
	return model.D{"result": string(content)}
}
