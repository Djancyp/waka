package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

type model struct {
	quitting bool
}

func (m model) Init() tea.Cmd {
	fmt.Fprintf(os.Stderr, ">>> INIT CALLED <<<\n")
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	fmt.Fprintf(os.Stderr, ">>> UPDATE CALLED: %T <<<\n", msg)
	if msg, ok := msg.(tea.KeyMsg); ok {
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m model) View() string {
	fmt.Fprintf(os.Stderr, ">>> VIEW CALLED <<<\n")
	if m.quitting {
		return "Bye!\n"
	}
	return "Press 'q' to quit\n"
}

func main() {
	fmt.Fprintf(os.Stderr, ">>> Starting Bubble Tea test <<<\n")
	p := tea.NewProgram(model{}, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, ">>> Program ended <<<\n")
}
