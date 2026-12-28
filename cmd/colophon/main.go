package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/aliefe04/colophon/internal/tui"
)

func main() {
	app, err := tui.NewApp()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing app: %v\n", err)
		os.Exit(1)
	}

	session := tui.NewGraphicsSession(app)
	defer session.Close()

	p := tea.NewProgram(session.Model(), session.ProgramOptions()...)
	if _, err := p.Run(); err != nil {
		_ = session.Close()
		fmt.Fprintf(os.Stderr, "Error running app: %v\n", err)
		os.Exit(1)
	}
}
