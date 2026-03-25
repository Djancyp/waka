package git

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Commit represents a git commit
type Commit struct {
	Hash      string
	ShortHash string
	Author    string
	Email     string
	Date      time.Time
	Message   string
	Body      string
	Files     []string
}

// Diff represents a git diff
type Diff struct {
	Commit   *Commit
	FileDiff string
	Stats    DiffStats
}

// DiffStats holds diff statistics
type DiffStats struct {
	FilesChanged int
	Insertions   int
	Deletions    int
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

// GitExtractor extracts git history and diffs
type GitExtractor struct {
	repoPath   string
	maxCommits int
}

// NewGitExtractor creates a new git extractor
func NewGitExtractor(repoPath string, maxCommits int) *GitExtractor {
	if maxCommits <= 0 {
		maxCommits = 100 // Default to last 100 commits
	}

	return &GitExtractor{
		repoPath:   repoPath,
		maxCommits: maxCommits,
	}
}

// ExtractCommits extracts commit history
func (g *GitExtractor) ExtractCommits(ctx context.Context) ([]*Commit, error) {
	// Get commit log
	cmd := exec.CommandContext(ctx, "git", "-C", g.repoPath, "log",
		"--pretty=format:%H|%h|%an|%ae|%ai|%s|%b",
		"-n", fmt.Sprintf("%d", g.maxCommits))

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get git log: %w", err)
	}

	commits := make([]*Commit, 0)
	scanner := bufio.NewScanner(strings.NewReader(string(output)))

	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, "|", 7)
		if len(parts) < 6 {
			continue
		}

		// Parse date
		date, err := time.Parse("2006-01-02 15:04:05 -0700", parts[4])
		if err != nil {
			date = time.Now()
		}

		commit := &Commit{
			Hash:      parts[0],
			ShortHash: parts[1],
			Author:    parts[2],
			Email:     parts[3],
			Date:      date,
			Message:   parts[5],
			Body:      parts[6],
		}

		// Get files changed in this commit
		files, err := g.getCommitFiles(ctx, commit.Hash)
		if err == nil {
			commit.Files = files
		}

		commits = append(commits, commit)
	}

	return commits, nil
}

// ExtractDiff extracts diff for a specific commit
func (g *GitExtractor) ExtractDiff(ctx context.Context, commitHash string) (*Diff, error) {
	// Get the commit info first
	commit, err := g.getCommit(ctx, commitHash)
	if err != nil {
		return nil, err
	}

	// Get the diff
	cmd := exec.CommandContext(ctx, "git", "-C", g.repoPath, "show",
		"--format=", // Don't include commit info in diff output
		commitHash)

	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get diff: %w", err)
	}

	// Get diff stats
	stats, err := g.getDiffStats(ctx, commitHash)
	if err != nil {
		stats = DiffStats{}
	}

	return &Diff{
		Commit:   commit,
		FileDiff: string(output),
		Stats:    stats,
	}, nil
}

// ExtractRecentDiffs extracts diffs for recent commits
func (g *GitExtractor) ExtractRecentDiffs(ctx context.Context, limit int) ([]*Diff, error) {
	commits, err := g.ExtractCommits(ctx)
	if err != nil {
		return nil, err
	}

	if limit > 0 && len(commits) > limit {
		commits = commits[:limit]
	}

	diffs := make([]*Diff, 0, len(commits))
	for _, commit := range commits {
		diff, err := g.ExtractDiff(ctx, commit.Hash)
		if err != nil {
			continue // Skip commits we can't get diffs for
		}
		diffs = append(diffs, diff)
	}

	return diffs, nil
}

// ChunkCommits chunks commit history for indexing
func (g *GitExtractor) ChunkCommits(ctx context.Context, chunkSize int) ([]*Document, error) {
	if chunkSize <= 0 {
		chunkSize = 5 // 5 commits per chunk
	}

	commits, err := g.ExtractCommits(ctx)
	if err != nil {
		return nil, err
	}

	documents := make([]*Document, 0)
	chunkIndex := 0

	for i := 0; i < len(commits); i += chunkSize {
		end := i + chunkSize
		if end > len(commits) {
			end = len(commits)
		}

		chunk := commits[i:end]
		doc := g.createCommitChunk(chunk, chunkIndex)
		documents = append(documents, doc)
		chunkIndex++
	}

	return documents, nil
}

// ChunkDiffs chunks diffs for indexing
func (g *GitExtractor) ChunkDiffs(ctx context.Context, diffs []*Diff, maxDiffSize int) ([]*Document, error) {
	if maxDiffSize <= 0 {
		maxDiffSize = 2000 // Max characters per diff chunk
	}

	documents := make([]*Document, 0)
	chunkIndex := 0

	for _, diff := range diffs {
		// Skip very large diffs
		if len(diff.FileDiff) > maxDiffSize*5 {
			continue
		}

		doc := g.createDiffChunk(diff, chunkIndex, maxDiffSize)
		documents = append(documents, doc)
		chunkIndex++
	}

	return documents, nil
}

// getCommitFiles gets list of files changed in a commit
func (g *GitExtractor) getCommitFiles(ctx context.Context, commitHash string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", g.repoPath, "show",
		"--name-only", "--format=", commitHash)

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	files := make([]string, 0)
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		file := strings.TrimSpace(scanner.Text())
		if file != "" {
			files = append(files, file)
		}
	}

	return files, nil
}

// getCommit gets a single commit
func (g *GitExtractor) getCommit(ctx context.Context, commitHash string) (*Commit, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", g.repoPath, "show",
		"--pretty=format:%H|%h|%an|%ae|%ai|%s|%b",
		"-s", commitHash)

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	parts := strings.SplitN(strings.TrimSpace(string(output)), "|", 7)
	if len(parts) < 6 {
		return nil, fmt.Errorf("invalid commit format")
	}

	date, _ := time.Parse("2006-01-02 15:04:05 -0700", parts[4])

	return &Commit{
		Hash:      parts[0],
		ShortHash: parts[1],
		Author:    parts[2],
		Email:     parts[3],
		Date:      date,
		Message:   parts[5],
		Body:      parts[6],
	}, nil
}

// getDiffStats gets statistics for a diff
func (g *GitExtractor) getDiffStats(ctx context.Context, commitHash string) (DiffStats, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", g.repoPath, "show",
		"--stat", "--format=", commitHash)

	output, err := cmd.Output()
	if err != nil {
		return DiffStats{}, err
	}

	// Parse stats from output
	stats := DiffStats{}
	lines := strings.Split(string(output), "\n")

	// Last line typically has the summary
	if len(lines) > 0 {
		summary := lines[len(lines)-1]
		// Example: "3 files changed, 15 insertions(+), 2 deletions(-)"
		if strings.Contains(summary, "file") {
			fmt.Sscanf(summary, "%d files changed, %d insertions(+), %d deletions(-)",
				&stats.FilesChanged, &stats.Insertions, &stats.Deletions)
		}
	}

	return stats, nil
}

// createCommitChunk creates a document chunk from commits
func (g *GitExtractor) createCommitChunk(commits []*Commit, chunkIndex int) *Document {
	var content strings.Builder

	content.WriteString(fmt.Sprintf("Git Commits (Batch %d)\n\n", chunkIndex+1))

	for _, commit := range commits {
		content.WriteString(fmt.Sprintf("Commit: %s\n", commit.ShortHash))
		content.WriteString(fmt.Sprintf("Author: %s <%s>\n", commit.Author, commit.Email))
		content.WriteString(fmt.Sprintf("Date: %s\n", commit.Date.Format("2006-01-02 15:04")))
		content.WriteString(fmt.Sprintf("Message: %s\n", commit.Message))
		if len(commit.Files) > 0 {
			content.WriteString(fmt.Sprintf("Files: %s\n", strings.Join(commit.Files, ", ")))
		}
		content.WriteString("\n")
	}

	// Generate ID
	hash := sha256.Sum256([]byte(fmt.Sprintf("git-commits:%d", chunkIndex)))
	id := hex.EncodeToString(hash[:8])

	return &Document{
		ID:      id,
		Content: content.String(),
		Metadata: DocumentMetadata{
			FilePath:   "git:commits",
			IndexedAt:  time.Now(),
			ChunkIndex: chunkIndex,
		},
	}
}

// createDiffChunk creates a document chunk from a diff
func (g *GitExtractor) createDiffChunk(diff *Diff, chunkIndex int, maxSize int) *Document {
	var content strings.Builder

	content.WriteString(fmt.Sprintf("Git Diff - %s\n", diff.Commit.ShortHash))
	content.WriteString(fmt.Sprintf("Author: %s\n", diff.Commit.Author))
	content.WriteString(fmt.Sprintf("Date: %s\n", diff.Commit.Date.Format("2006-01-02")))
	content.WriteString(fmt.Sprintf("Message: %s\n\n", diff.Commit.Message))

	content.WriteString("Changes:\n")
	content.WriteString(fmt.Sprintf("  Files: %d, + %d, - %d\n\n",
		diff.Stats.FilesChanged, diff.Stats.Insertions, diff.Stats.Deletions))

	// Truncate diff if too large
	diffText := diff.FileDiff
	if len(diffText) > maxSize {
		diffText = diffText[:maxSize] + "\n\n... (truncated)"
	}

	content.WriteString(diffText)

	// Generate ID
	hash := sha256.Sum256([]byte(fmt.Sprintf("git-diff:%s:%d", diff.Commit.ShortHash, chunkIndex)))
	id := hex.EncodeToString(hash[:8])

	return &Document{
		ID:      id,
		Content: content.String(),
		Metadata: DocumentMetadata{
			FilePath:   fmt.Sprintf("git:diff:%s", diff.Commit.ShortHash),
			IndexedAt:  time.Now(),
			ChunkIndex: chunkIndex,
		},
	}
}

// IsGitRepo checks if a directory is a git repository
func IsGitRepo(path string) bool {
	cmd := exec.Command("git", "-C", path, "rev-parse", "--git-dir")
	return cmd.Run() == nil
}

// GetRepoRoot gets the root of the git repository
func GetRepoRoot(path string) (string, error) {
	cmd := exec.Command("git", "-C", path, "rev-parse", "--show-toplevel")
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}
