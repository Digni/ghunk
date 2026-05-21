// Command hunk is a review-first terminal diff viewer for agent-authored
// changesets: a Go port of modem-dev/hunk.
package main

import (
	"fmt"
	"os"

	"github.com/digni/ghunk/internal/broker"
	"github.com/digni/ghunk/internal/cli"
	"github.com/digni/ghunk/internal/config"
	"github.com/digni/ghunk/internal/loader"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/pager"
	"github.com/digni/ghunk/internal/session"
	"github.com/digni/ghunk/internal/theme"
	"github.com/digni/ghunk/internal/tui"
	"github.com/mattn/go-isatty"
)

// runner is the composition root that wires parsed commands to subsystems.
type runner struct{}

func (runner) RunApp(input model.CliInput, isPager bool) error {
	cwd, _ := os.Getwd()
	boot, err := loader.LoadAppBootstrap(input, cwd)
	if err != nil {
		return err
	}

	commandKind := inputKind(input)
	prefs := config.Resolve(cwd, commandKind, input.Opts(), isPager)
	if prefs.Theme == "" {
		prefs.Theme = theme.DefaultThemeName
	}

	interactive := isatty.IsTerminal(os.Stdout.Fd()) && !isPager
	if !interactive {
		return pager.RenderStaticBoot(boot, prefs, os.Stdout)
	}
	return tui.Run(boot, prefs)
}

func (runner) RunPager(opts model.CommonOptions) error {
	cwd, _ := os.Getwd()
	return pager.Run(opts, cwd)
}

func (runner) RunDaemon() error { return broker.Serve() }

func (runner) RunSession(tokens []string) error { return session.Run(tokens) }

func inputKind(in model.CliInput) string {
	switch in.(type) {
	case model.VcsCommandInput:
		return "diff"
	case model.ShowCommandInput:
		return "show"
	case model.StashShowCommandInput:
		return "stash-show"
	case model.FileCommandInput:
		return "diff"
	case model.PatchCommandInput:
		return "patch"
	case model.DiffToolCommandInput:
		return "difftool"
	}
	return "diff"
}

func main() {
	if err := cli.Execute(runner{}); err != nil {
		fmt.Fprintln(os.Stderr, "ghunk:", err)
		os.Exit(1)
	}
}
