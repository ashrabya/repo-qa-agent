// Package cmd implements the repo-qa-agent Cobra CLI: a root command with
// persistent repo/model/API-key flags, and two subcommands — "ask" for a
// single question and "chat" for an interactive REPL.
package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// Flags shared by every subcommand, populated by Cobra's persistent flags
// and validated once in PersistentPreRunE before any subcommand runs.
var (
	repoPath      string
	modelName     string
	apiKeyFlag    string
	maxIterations int
	verbose       bool
)

var rootCmd = &cobra.Command{
	Use:   "repo-qa-agent",
	Short: "A local agentic AI that answers questions about a code repository",
	Long: `repo-qa-agent is a small agentic AI, powered by Google's Gemini API,
that answers questions about a code repository.

It gives the LLM exactly two tools:

  search_code(query)   grep-style search across the repository
  read_file(path)      sandboxed read of a file (optionally a line range)

The agent reasons in a ReAct loop, calling tools as needed, until it can
give a grounded answer.

The Gemini API key is read from the GEMINI_API_KEY environment variable,
which can be set directly or loaded from a .env file in the current
directory (see .env.example). No key is ever hard-coded or logged.`,
	Example: `  repo-qa-agent ask "Where is the database connection configured?" --repo ./myproject
  repo-qa-agent chat --repo ./myproject --model gemini-2.5-flash
  repo-qa-agent chat -v`,
	SilenceUsage:  true,
	SilenceErrors: false,
	PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
		abs, err := filepath.Abs(repoPath)
		if err != nil {
			return fmt.Errorf("invalid --repo path: %w", err)
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("--repo path %q is not a valid directory", abs)
		}
		repoPath = abs

		// If --model wasn't explicitly passed, allow a GEMINI_MODEL entry
		// in the environment (or .env, already loaded by main.go) to
		// override the built-in default.
		if !cmd.Flags().Changed("model") {
			if envModel := os.Getenv("GEMINI_MODEL"); envModel != "" {
				modelName = envModel
			}
		}
		return nil
	},
	// Running the bare root command (no subcommand) starts the interactive
	// chat REPL, so `repo-qa-agent` alone is a friendly entrypoint.
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runChat(cmd)
	},
}

// Execute runs the root command; main.go's only job is to call this.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func init() {
	flags := rootCmd.PersistentFlags()
	flags.StringVarP(&repoPath, "repo", "r", ".", "Path to the repository to answer questions about")
	flags.StringVarP(&modelName, "model", "m", "gemini-2.5-flash", "Gemini model name (e.g. gemini-2.5-flash, gemini-2.5-pro)")
	flags.StringVar(&apiKeyFlag, "api-key", "", "Gemini API key (overrides the GEMINI_API_KEY env var / .env file — prefer the env var so the key isn't left in shell history)")
	flags.IntVar(&maxIterations, "max-iterations", 8, "Maximum agent reasoning/tool-call iterations per question")
	flags.BoolVarP(&verbose, "verbose", "v", false, "Print the agent's intermediate reasoning and tool calls")
}
