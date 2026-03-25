package commands

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/yourorg/waka/internal/logger"
	"github.com/yourorg/waka/pkg/tui"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

// interactiveCmd represents the interactive command
var interactiveCmd = &cobra.Command{
	Use:   "interactive",
	Short: "Start interactive chat mode",
	Long:  `Start an interactive chat session with waka. Type your messages and press Enter to send.`,
	RunE:  runInteractiveMode,
}

func init() {
	rootCmd.AddCommand(interactiveCmd)
}

func runInteractiveMode(cmd *cobra.Command, args []string) error {
	if debug {
		if err := logger.Init(true, ""); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: Failed to initialize logger: %v\n", err)
		} else {
			defer logger.Close()
			logger.Info("Debug logging enabled")
			logger.Info("Command: interactive")
		}
	}

	if isTerminal() {
		return runTUIMode()
	}

	return runSimpleInteractiveMode(cmd, args)
}

// isTerminal checks if we're in a proper terminal.
func isTerminal() bool {
	if !isatty.IsTerminal(os.Stdout.Fd()) && !isatty.IsCygwinTerminal(os.Stdout.Fd()) {
		logger.Debug("isTerminal: stdout is not a terminal")
		return false
	}
	logger.Debug("isTerminal: stdout is a terminal")
	return true
}

// runTUIMode runs the Bubble Tea TUI.
func runTUIMode() error {
	logger.Debug("runTUIMode: Starting TUI")
	m := tui.New()

	logger.Debug("runTUIMode: Creating tea program")
	p := tea.NewProgram(m, tea.WithoutCatchPanics())

	// Wire up p.Send() so the streaming goroutine can reach the event loop.
	m.SetProgram(p)

	logger.Debug("runTUIMode: Running tea program")
	resultModel, err := p.Run()
	logger.Debug("runTUIMode: Tea program ended, error: %v, result type: %T", err, resultModel)

	if resultModel != nil {
		if tm, ok := resultModel.(*tui.Model); ok {
			if client := tm.GetClient(); client != nil && client.IsLoaded() {
				logger.Debug("runTUIMode: Unloading model")
				ctx := context.Background()
				if uerr := client.Unload(ctx); uerr != nil {
					logger.Error("runTUIMode: Failed to unload model: %v", uerr)
				}
			}
		}
	}

	return err
}

// runSimpleInteractiveMode runs simple text-based interactive mode.
func runSimpleInteractiveMode(cmd *cobra.Command, args []string) error {
	fmt.Println("🦅 Starting interactive mode (text mode)...")
	fmt.Println("Type 'quit' or 'exit' to end the session.")
	fmt.Println()

	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Print("> ")

		input, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				fmt.Println("\nGoodbye! 👋")
				return nil
			}
			return fmt.Errorf("error reading input: %w", err)
		}

		input = strings.TrimSpace(input)

		if input == "" {
			continue
		}

		if strings.HasPrefix(input, "/") {
			if err := handleCommand(input); err != nil {
				fmt.Printf("Error: %v\n", err)
			}
			continue
		}

		if input == "quit" || input == "exit" {
			fmt.Println("Goodbye! 👋")
			break
		}

		fmt.Printf("You said: %s\n", input)
		fmt.Println("[AI response will appear here]")
		fmt.Println()
	}

	return nil
}

func handleCommand(input string) error {
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return nil
	}

	switch parts[0] {
	case "/help", "/h":
		showInteractiveHelp()
	case "/clear", "/cls":
		fmt.Print("\033[H\033[2J")
		fmt.Println("🦅 waka - Interactive mode cleared")
		fmt.Println()
	case "/version":
		fmt.Printf("waka version %s\n", version)
	default:
		return fmt.Errorf("unknown command: %s. Type '/help' for available commands", parts[0])
	}

	return nil
}

func showInteractiveHelp() {
	fmt.Println(`
🦅 waka - Interactive Mode Help

Commands:
  /help, /h     Show this help message
  /clear, /cls  Clear the screen
  /version      Show version information
  quit, exit    Exit interactive mode

Tips:
  • Type your message and press Enter to chat
  • Use slash commands for special actions
  • Press Ctrl+C to exit anytime

More features coming soon!
`)
}
