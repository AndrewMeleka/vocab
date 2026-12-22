package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "vocab",
	Short: "AI-powered spaced-repetition vocab CLI",
	Long: `vocab is a terminal vocabulary trainer.

It uses a Leitner spaced-repetition algorithm to schedule reviews and an LLM,
served by Ollama or an OpenAI-compatible server such as llama.cpp, as both
dictionary and tutor (definitions, examples, word suggestions, micro-stories).

Run with no arguments to open the interactive dashboard.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runDashboard()
	},
	SilenceUsage: true,
}

// SetVersion wires the build-time version into the root command, enabling
// `vocab --version`.
func SetVersion(v string) {
	rootCmd.Version = v
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
