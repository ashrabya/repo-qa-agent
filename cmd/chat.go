package cmd

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tmc/langchaingo/chains"

	"github.com/ashrabya/repo-qa-agent/internal/agent"
)

var chatCmd = &cobra.Command{
	Use:   "chat",
	Short: "Start an interactive REPL to ask multiple questions about the repository",
	Long: `Chat starts an interactive prompt: type a question, press Enter, and the
agent answers using search_code and read_file as needed. Type 'exit' or
press Ctrl+D to quit.`,
	Example: `  repo-qa-agent chat --repo ./myproject --model gemini-2.5-flash
  repo-qa-agent chat -v`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runChat(cmd)
	},
}

func init() {
	rootCmd.AddCommand(chatCmd)
}

// runChat builds the agent and runs the interactive REPL loop. It backs
// both the explicit `chat` subcommand and the bare root command.
func runChat(cmd *cobra.Command) error {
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

	out := cmd.OutOrStdout()
	ctx := context.Background()

	fmt.Fprintf(out, "Repo Q&A Agent ready.\n  Repository: %s\n  Model:      %s\n", repoPath, modelName)
	fmt.Fprintln(out, "Type a question and press Enter. Type 'exit' or press Ctrl+D to quit.")

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Fprint(out, "\n> ")
		if !scanner.Scan() {
			fmt.Fprintln(out)
			return nil
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" {
			return nil
		}

		answer, err := chains.Run(ctx, executor, line)
		if err != nil {
			fmt.Fprintf(out, "Error: %v\n", err)
			continue
		}
		fmt.Fprintln(out, answer)
	}
}
