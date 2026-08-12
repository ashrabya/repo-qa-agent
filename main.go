// Command repo-qa-agent is a local agentic AI that answers questions about
// a code repository, powered by Google's Gemini API and exactly two
// tools: search_code and read_file. See cmd/root.go for the CLI surface.
package main

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"

	"github.com/ashrabya/repo-qa-agent/cmd"
)

func main() {
	// Load a .env file from the current directory if one exists, so
	// GEMINI_API_KEY (and anything else) can be sourced from it instead of
	// requiring the shell environment to be exported manually. It's
	// intentionally not fatal if no .env file is present — the variable
	// may already be exported in the environment (e.g. in CI).
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Warning: failed to load .env file: %v\n", err)
	}

	cmd.Execute()
}
