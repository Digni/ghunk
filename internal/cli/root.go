// Package cli builds the hunk command tree and translates arguments into the
// normalized model.CliInput consumed by the loader, delegating execution to a
// Runner supplied by the composition root.
package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/paths"
	"github.com/digni/ghunk/internal/version"
	"github.com/spf13/cobra"
)

// Runner executes a fully-parsed command. Implemented by main.
type Runner interface {
	// RunApp opens the interactive viewer (or static render when not a TTY).
	RunApp(input model.CliInput, pager bool) error
	// RunPager handles `hunk pager` stdin detection.
	RunPager(opts model.CommonOptions) error
	// RunDaemon starts the local session broker daemon.
	RunDaemon() error
	// RunSession parses and executes `hunk session ...` subcommands.
	RunSession(tokens []string) error
}

// Execute parses os.Args and runs the matching command.
func Execute(r Runner) error {
	root := newRoot(r)
	return root.Execute()
}

func newRoot(r Runner) *cobra.Command {
	root := &cobra.Command{
		Use:           "ghunk",
		Short:         "Desktop-inspired terminal diff viewer for agent-authored changesets",
		Version:       version.Resolve(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	root.SetVersionTemplate(version.Resolve() + "\n")
	root.CompletionOptions.DisableDefaultCmd = true

	root.AddCommand(
		newDiffCmd(r),
		newShowCmd(r),
		newStashCmd(r),
		newPatchCmd(r),
		newPagerCmd(r),
		newDifftoolCmd(r),
		newSessionCmd(r),
		newSkillCmd(),
		newDaemonCmd(r),
	)
	return root
}

func cwd() string {
	d, err := os.Getwd()
	if err != nil {
		return "."
	}
	return d
}

func newDiffCmd(r Runner) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "diff [targets...] [-- pathspec...]",
		Short: "review working tree changes or compare two concrete files",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			positional, pathspecs := splitDashArgs(cmd, args)
			opts := buildCommonOptions(cmd)

			staged, _ := cmd.Flags().GetBool("staged")
			cached, _ := cmd.Flags().GetBool("cached")
			staged = staged || cached

			var input model.CliInput
			switch {
			case len(positional) == 0:
				input = model.VcsCommandInput{Staged: staged, Pathspecs: pathspecs, Options: opts}
			case len(positional) == 1:
				input = model.VcsCommandInput{Range: positional[0], Staged: staged, Pathspecs: pathspecs, Options: opts}
			default:
				if !staged && len(pathspecs) == 0 && len(positional) == 2 && areExistingFiles(positional[0], positional[1]) {
					input = model.FileCommandInput{Left: positional[0], Right: positional[1], Options: opts}
				} else {
					input = model.VcsCommandInput{Range: positional[0], Staged: staged, Pathspecs: positional[1:], Options: opts}
				}
			}
			return r.RunApp(input, opts.Pager)
		},
	}
	addCommonFlags(cmd)
	addWatchFlag(cmd)
	cmd.Flags().Bool("staged", false, "show staged changes instead of the working tree")
	cmd.Flags().Bool("cached", false, "alias for --staged")
	cmd.Flags().Bool("exclude-untracked", false, "exclude untracked files from working tree reviews")
	cmd.Flags().Bool("no-exclude-untracked", false, "include untracked files in working tree reviews")
	_ = cmd.Flags().MarkHidden("no-exclude-untracked")
	return cmd
}

func newShowCmd(r Runner) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "show [ref] [-- pathspec...]",
		Short: "review the last commit or a given ref",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			positional, pathspecs := splitDashArgs(cmd, args)
			opts := buildCommonOptions(cmd)
			ref := ""
			if len(positional) > 0 {
				ref = positional[0]
			}
			return r.RunApp(model.ShowCommandInput{Ref: ref, Pathspecs: pathspecs, Options: opts}, opts.Pager)
		},
	}
	addCommonFlags(cmd)
	addWatchFlag(cmd)
	return cmd
}

func newStashCmd(r Runner) *cobra.Command {
	stash := &cobra.Command{Use: "stash", Short: "review stash entries"}
	show := &cobra.Command{
		Use:   "show [ref]",
		Short: "review a stash entry as a full Hunk changeset",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := buildCommonOptions(cmd)
			ref := ""
			if len(args) > 0 {
				ref = args[0]
			}
			return r.RunApp(model.StashShowCommandInput{Ref: ref, Options: opts}, opts.Pager)
		},
	}
	addCommonFlags(show)
	addWatchFlag(show)
	stash.AddCommand(show)
	return stash
}

func newPatchCmd(r Runner) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "patch [file]",
		Short: "review a patch file, or read a patch from stdin",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := buildCommonOptions(cmd)
			file := ""
			if len(args) > 0 {
				file = args[0]
			}
			return r.RunApp(model.PatchCommandInput{File: file, Options: opts}, opts.Pager)
		},
	}
	addCommonFlags(cmd)
	addWatchFlag(cmd)
	return cmd
}

func newPagerCmd(r Runner) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pager",
		Short: "general Git pager wrapper with diff detection",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := buildCommonOptions(cmd)
			opts.Pager = true
			return r.RunPager(opts)
		},
	}
	addCommonFlags(cmd)
	return cmd
}

func newDifftoolCmd(r Runner) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "difftool <left> <right> [path]",
		Short: "review Git difftool file pairs",
		Args:  cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := buildCommonOptions(cmd)
			path := ""
			if len(args) == 3 {
				path = args[2]
			}
			return r.RunApp(model.DiffToolCommandInput{Left: args[0], Right: args[1], Path: path, Options: opts}, opts.Pager)
		},
	}
	addCommonFlags(cmd)
	addWatchFlag(cmd)
	return cmd
}

func newSkillCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "print the bundled Hunk review skill path",
	}
	pathCmd := &cobra.Command{
		Use:   "path",
		Short: "print the bundled Hunk review skill path",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintln(os.Stdout, paths.BundledSkillPath())
			return nil
		},
	}
	cmd.AddCommand(pathCmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error { return cmd.Help() }
	return cmd
}

func newDaemonCmd(r Runner) *cobra.Command {
	cmd := &cobra.Command{Use: "daemon", Short: "run the local Hunk session daemon"}
	serve := &cobra.Command{
		Use:   "serve",
		Short: "run the local Hunk session daemon and websocket session broker",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return r.RunDaemon()
		},
	}
	cmd.AddCommand(serve)
	// `ghunk mcp serve` is an accepted alias of daemon serve.
	cmd.Aliases = []string{"mcp"}
	return cmd
}

func newSessionCmd(r Runner) *cobra.Command {
	cmd := &cobra.Command{
		Use:                "session",
		Short:              "inspect or control a live Hunk session",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return r.RunSession(args)
		},
	}
	return cmd
}

// areExistingFiles reports whether both paths are regular files on disk.
func areExistingFiles(left, right string) bool {
	for _, p := range []string{left, right} {
		abs := p
		if !filepath.IsAbs(p) {
			abs = filepath.Join(cwd(), p)
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			return false
		}
	}
	return true
}
