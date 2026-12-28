package main

import (
	"os"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/aliefe04/colophon/internal/cli"
	"github.com/aliefe04/colophon/internal/tui"
)

var version = "dev"

var releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

func resolveVersion(v string, info *debug.BuildInfo, ok bool) string {
	if v != "dev" && v != "" {
		return v
	}
	if ok && info != nil && releaseTag.MatchString(info.Main.Version) {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return v
}

func main() {
	info, ok := debug.ReadBuildInfo()
	code := cli.Run(os.Args[1:], cli.Dependencies{
		RunTUI:  tui.Run,
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Version: resolveVersion(version, info, ok),
	})
	if code != 0 {
		os.Exit(code)
	}
}
