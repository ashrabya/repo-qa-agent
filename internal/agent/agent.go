// Package agent builds the ReAct-style agent executor shared by every CLI
// subcommand: a Gemini LLM (Google AI / Generative Language API) wired to
// exactly two tools, search_code and read_file, both sandboxed to a
// repository path.
package agent

import (
	"context"
	"fmt"
	"os"

	"github.com/tmc/langchaingo/agents"
	"github.com/tmc/langchaingo/callbacks"
	"github.com/tmc/langchaingo/llms/googleai"
	"github.com/tmc/langchaingo/tools"

	"github.com/ashrabya/repo-qa-agent/internal/tools/readfile"
	"github.com/ashrabya/repo-qa-agent/internal/tools/searchcode"
)

// Config controls how the agent and its underlying LLM are constructed.
type Config struct {
	// RepoPath is the absolute path to the repository the agent may search
	// and read from. Both tools are sandboxed to this directory.
	RepoPath string
	// Model is the Gemini model name, e.g. "gemini-2.5-flash" or
	// "gemini-2.5-pro".
	Model string
	// APIKey is the Gemini API key. If empty, New falls back to the
	// GEMINI_API_KEY environment variable (which main.go pre-loads from a
	// .env file, if present, via godotenv).
	APIKey string
	// MaxIterations bounds how many reason/act loop iterations the agent
	// may take per question before giving up.
	MaxIterations int
	// Verbose, when true, logs each intermediate tool call and observation
	// to stdout via langchaingo's callbacks.LogHandler.
	Verbose bool
}

// New builds a ReAct-style agent executor (langchaingo's OneShotAgent +
// Executor) wired to Gemini via the Google AI (Generative Language) API
// and exactly two tools: search_code and read_file.
func New(cfg Config) (*agents.Executor, error) {
	apiKey := resolveAPIKey(cfg.APIKey)
	if apiKey == "" {
		return nil, fmt.Errorf(
			"no Gemini API key found: set GEMINI_API_KEY in your environment or a .env file " +
				"(see .env.example), or pass --api-key. Get a key at https://aistudio.google.com/apikey",
		)
	}

	model := cfg.Model
	if model == "" {
		model = "gemini-2.5-flash"
	}

	llm, err := googleai.New(
		context.Background(),
		googleai.WithAPIKey(apiKey),
		googleai.WithDefaultModel(model),
	)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to initialize Gemini client (check that GEMINI_API_KEY is valid and model %q exists): %w",
			model, err,
		)
	}

	// Exactly two tools, as required: search_code and read_file.
	agentTools := []tools.Tool{
		searchcode.New(cfg.RepoPath),
		readfile.New(cfg.RepoPath),
	}

	maxIter := cfg.MaxIterations
	if maxIter <= 0 {
		maxIter = 8
	}
	a := agents.NewOneShotAgent(llm, agentTools, agents.WithMaxIterations(maxIter))

	var executorOpts []agents.Option
	if cfg.Verbose {
		executorOpts = append(executorOpts, agents.WithCallbacksHandler(callbacks.LogHandler{}))
	}

	return agents.NewExecutor(a, executorOpts...), nil
}

// resolveAPIKey prefers an explicitly-passed key (e.g. --api-key) and
// otherwise falls back to the GEMINI_API_KEY environment variable, which
// may itself have been populated from a .env file by main.go at startup.
func resolveAPIKey(explicit string) string {
	if explicit != "" {
		return explicit
	}
	return os.Getenv("GEMINI_API_KEY")
}
