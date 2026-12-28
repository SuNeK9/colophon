package main

import (
	"os"

	"github.com/aliefe04/colophon/internal/cli"
	"github.com/aliefe04/colophon/internal/tui"
)

var version = "dev"

func main() {
	code := cli.Run(os.Args[1:], cli.Dependencies{
		RunTUI:  tui.Run,
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Version: version,
	})
	if code != 0 {
		os.Exit(code)
	}
}
