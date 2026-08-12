package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tmc/langchaingo/chains"

	"github.com/ashrabya/repo-qa-agent/internal/agent"
)

var askCmd = &cobra.Command{
	Use:   "ask [question]",
	Short: "Ask a single question about the repository and print the answer",
	Long: `Ask sends one question through the agent's ReAct loop — the LLM may call
search_code and/or read_file any number of times before answering — and
prints the final answer to stdout.`,
	Example: `  repo-qa-agent ask "Where is the database connection configured?" --repo ./myproject
  repo-qa-agent ask "What does main.go do?" -m gemini-2.5-pro -v
  repo-qa-agent ask "How does error handling work here?"`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		question := strings.Join(args, " ")

		executor, err := agent.New(agent.Config{
			RepoPath:      repoPath,
			Model:         modelName,
			APIKey:        apiKeyFlag,
			MaxIterations: maxIterations,
			Verbose:       verbose,
		})
		if err != nil {
			return err
		}

		answer, err := chains.Run(context.Background(), executor, question)
		if err != nil {
			return fmt.Errorf("agent failed to answer: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), answer)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(askCmd)
}
