// Package searchcode implements the "search_code" agent tool.
//
// It performs a simple, dependency-free, case-insensitive substring search
// across the text files of a repository and returns matching file paths,
// line numbers, and line content — similar to a lightweight `grep -rn`.
package searchcode

import (
	"bufio"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// maxResults caps how many matching lines are returned so the tool
	// output stays small enough to fit comfortably in the LLM's context.
	maxResults = 40
	// maxFileSize skips scanning files larger than this (likely binaries,
	// lockfiles, or generated assets that aren't useful for Q&A).
	maxFileSize = 1 << 20 // 1 MiB
	// maxLineLen truncates very long lines (e.g. minified files).
	maxLineLen = 200
)

// skipDirs lists directory names that are never worth searching.
var skipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, "vendor": true,
	".idea": true, ".vscode": true,
	"dist": true, "build": true, "bin": true, "target": true,
}

// binaryExts lists file extensions skipped because they are not text.
var binaryExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".ico": true,
	".pdf": true, ".zip": true, ".tar": true, ".gz": true, ".7z": true,
	".exe": true, ".bin": true, ".so": true, ".dll": true, ".dylib": true,
	".woff": true, ".woff2": true, ".ttf": true, ".eot": true,
	".mp4": true, ".mp3": true, ".mov": true, ".class": true, ".jar": true,
	".lock": true,
}

// Tool implements the langchaingo tools.Tool interface for code search.
type Tool struct {
	// Root is the absolute path to the repository being searched.
	Root string
}

// New returns a search_code Tool rooted at the given repository path.
func New(root string) *Tool {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return &Tool{Root: abs}
}

// Name identifies the tool to the LLM/agent framework.
func (t *Tool) Name() string {
	return "search_code"
}

// Description tells the LLM when and how to call this tool. Wording here
// directly affects tool-selection quality, so keep it precise.
func (t *Tool) Description() string {
	return "Searches the repository source code for a text query (case-insensitive substring match). " +
		"Input should be a plain search term or short phrase, e.g. a function name, type, variable, " +
		"error string, or keyword — NOT a regex. " +
		"Returns matching files with line numbers and the matching line content, in the form " +
		"'relative/path.go:42: <line content>'. " +
		"Use this tool first to locate where something is defined or used, then use read_file " +
		"to view the surrounding code."
}

// Call executes the search. It walks the repository tree, skipping common
// non-source directories and binary files, and collects lines containing
// the query as a case-insensitive substring.
func (t *Tool) Call(_ context.Context, input string) (string, error) {
	query := strings.Trim(strings.TrimSpace(input), `"'`)
	if query == "" {
		return "Error: search_code requires a non-empty query string.", nil
	}
	lowerQuery := strings.ToLower(query)

	var results []string
	walkErr := filepath.WalkDir(t.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries rather than failing the whole search
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if len(results) >= maxResults {
			return nil
		}
		if binaryExts[strings.ToLower(filepath.Ext(path))] {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxFileSize {
			return nil
		}

		matches, err := grepFile(path, lowerQuery, maxResults-len(results))
		if err != nil {
			return nil // skip files we fail to read (permissions, encoding, etc.)
		}
		if len(matches) > 0 {
			rel, err := filepath.Rel(t.Root, path)
			if err != nil {
				rel = path
			}
			for _, m := range matches {
				results = append(results, fmt.Sprintf("%s:%d: %s", rel, m.line, m.text))
			}
		}
		return nil
	})
	if walkErr != nil {
		return "", fmt.Errorf("search_code failed walking repository: %w", walkErr)
	}

	if len(results) == 0 {
		return fmt.Sprintf("No matches found for %q in the repository.", query), nil
	}

	header := fmt.Sprintf("Found %d match(es) for %q", len(results), query)
	if len(results) >= maxResults {
		header += fmt.Sprintf(" (showing first %d — narrow your query for more precise results)", maxResults)
	}
	return header + ":\n" + strings.Join(results, "\n"), nil
}

type match struct {
	line int
	text string
}

// grepFile scans a single file line-by-line for the given lowercase query,
// returning at most `limit` matches.
func grepFile(path string, lowerQuery string, limit int) ([]match, error) {
	if limit <= 0 {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []match
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		if strings.Contains(strings.ToLower(line), lowerQuery) {
			trimmed := strings.TrimSpace(line)
			if len(trimmed) > maxLineLen {
				trimmed = trimmed[:maxLineLen] + "..."
			}
			out = append(out, match{line: lineNum, text: trimmed})
			if len(out) >= limit {
				break
			}
		}
	}
	// A scanner error (e.g. binary content with very long "lines") is not
	// fatal — just return whatever we found so far.
	return out, nil
}
