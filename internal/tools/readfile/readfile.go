// Package readfile implements the "read_file" agent tool.
//
// It safely reads a file (or a line range within a file) from within the
// repository root, refusing any path that would escape that root.
package readfile

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// maxLines caps how many lines are returned per call.
	maxLines = 400
	// maxChars caps total output size regardless of line count.
	maxChars = 20000
)

// Tool implements the langchaingo tools.Tool interface for reading files.
type Tool struct {
	// Root is the absolute path to the repository root. All reads are
	// sandboxed to this directory.
	Root string
}

// New returns a read_file Tool rooted at the given repository path.
func New(root string) *Tool {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return &Tool{Root: abs}
}

// Name identifies the tool to the LLM/agent framework.
func (t *Tool) Name() string {
	return "read_file"
}

// Description tells the LLM when and how to call this tool.
func (t *Tool) Description() string {
	return "Reads and returns the contents of a file from the repository. " +
		"Input should be a file path relative to the repository root, e.g. 'internal/server/handler.go'. " +
		"Optionally append a line range to read only part of a large file, e.g. " +
		"'internal/server/handler.go:10-60'. " +
		"Use search_code first to find the right path, then use read_file to inspect it. " +
		"Output is truncated for very large files — request a narrower line range if needed."
}

// Call reads the requested file (optionally a line range) and returns its
// contents, sandboxed to the repository root.
func (t *Tool) Call(_ context.Context, input string) (string, error) {
	raw := strings.Trim(strings.TrimSpace(input), `"'`)
	if raw == "" {
		return "Error: read_file requires a file path.", nil
	}

	pathPart, startLine, endLine := splitRange(raw)

	cleanRel := filepath.Clean(strings.TrimPrefix(pathPart, "/"))
	fullPath := filepath.Join(t.Root, cleanRel)
	absFull, err := filepath.Abs(fullPath)
	if err != nil {
		return fmt.Sprintf("Error: invalid path %q: %v", pathPart, err), nil
	}

	// Sandbox check: refuse anything that resolves outside the repo root.
	if absFull != t.Root && !strings.HasPrefix(absFull, t.Root+string(os.PathSeparator)) {
		return fmt.Sprintf("Error: access to %q is outside the repository root and is not allowed.", pathPart), nil
	}

	info, err := os.Stat(absFull)
	if err != nil {
		return fmt.Sprintf("Error: could not access %q: %v", pathPart, err), nil
	}
	if info.IsDir() {
		entries, err := os.ReadDir(absFull)
		if err != nil {
			return fmt.Sprintf("Error: could not list directory %q: %v", pathPart, err), nil
		}
		var names []string
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
		return fmt.Sprintf("%q is a directory, not a file. Contents:\n%s", pathPart, strings.Join(names, "\n")), nil
	}

	data, err := os.ReadFile(absFull)
	if err != nil {
		return fmt.Sprintf("Error reading %q: %v", pathPart, err), nil
	}

	lines := strings.Split(string(data), "\n")
	if startLine > 0 {
		if startLine > len(lines) {
			startLine = len(lines)
		}
		if endLine <= 0 || endLine > len(lines) {
			endLine = len(lines)
		}
		if startLine < 1 {
			startLine = 1
		}
		lines = lines[startLine-1 : endLine]
	}

	truncatedLines := false
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		truncatedLines = true
	}

	out := strings.Join(lines, "\n")
	truncatedChars := false
	if len(out) > maxChars {
		out = out[:maxChars]
		truncatedChars = true
	}

	result := fmt.Sprintf("File: %s\n---\n%s", pathPart, out)
	if truncatedLines || truncatedChars {
		result += "\n---\n[Output truncated. Re-call read_file with a narrower line range, e.g. " +
			pathPart + ":1-100, to see more.]"
	}
	return result, nil
}

// splitRange separates an optional trailing ":start-end" or ":line" suffix
// from a file path. If no valid range suffix is present, it returns the
// original string unchanged with startLine/endLine both 0 (meaning "whole
// file").
func splitRange(raw string) (path string, startLine, endLine int) {
	idx := strings.LastIndex(raw, ":")
	if idx == -1 || idx == len(raw)-1 {
		return raw, 0, 0
	}
	rangePart := raw[idx+1:]
	s, e, ok := parseRange(rangePart)
	if !ok {
		return raw, 0, 0
	}
	return raw[:idx], s, e
}

// parseRange parses "N" or "N-M" into a (start, end) pair.
func parseRange(s string) (int, int, bool) {
	parts := strings.SplitN(s, "-", 2)
	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || start <= 0 {
		return 0, 0, false
	}
	if len(parts) == 1 {
		return start, start, true
	}
	end, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || end < start {
		return 0, 0, false
	}
	return start, end, true
}
