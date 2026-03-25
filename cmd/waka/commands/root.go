package commands

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	version = "0.1.0-dev"
	verbose = false
	debug   = false
)

// rootCmd is the base command
var rootCmd = &cobra.Command{
	Use:   "waka",
	Short: "🦅 Local AI-powered CLI agent",
	Long: `Waka is a privacy-first, offline-capable CLI agent powered by local AI models.
Built with Go and powered by llama.cpp via kronk.

Features:
  • Local-First AI - Runs entirely offline using local LLM models
  • Privacy-Preserving - Your data never leaves your machine
  • Cost-Free - No API costs or usage limits
  • Tool Execution - Can execute shell commands, read/write files`,
	Run: func(cmd *cobra.Command, args []string) {
		// Default to interactive mode when no command is specified
		runInteractiveMode(cmd, args)
	},
}

// Execute runs the root command
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "Enable verbose output")
	rootCmd.PersistentFlags().BoolVarP(&debug, "debug", "d", false, "Enable debug logging to waka.log")
}
