package cli

import (
	"github.com/digni/ghunk/internal/model"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// addCommonFlags registers the review view flags shared by every input mode.
func addCommonFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.String("mode", "", "layout mode: auto, split, stack")
	f.String("theme", "", "named theme override")
	f.String("agent-context", "", "JSON sidecar with agent rationale")
	f.Bool("pager", false, "use pager-style chrome and controls")
	f.Bool("line-numbers", false, "show line numbers")
	f.Bool("no-line-numbers", false, "hide line numbers")
	f.Bool("wrap", false, "wrap long diff lines")
	f.Bool("no-wrap", false, "truncate long diff lines to one row")
	f.Bool("hunk-headers", false, "show hunk metadata rows")
	f.Bool("no-hunk-headers", false, "hide hunk metadata rows")
	f.Bool("agent-notes", false, "show agent notes by default")
	f.Bool("no-agent-notes", false, "hide agent notes by default")
}

// addWatchFlag registers --watch on review commands that can reopen input.
func addWatchFlag(cmd *cobra.Command) {
	cmd.Flags().Bool("watch", false, "auto-reload when the current diff input changes")
}

// pairedBool resolves a --flag/--no-flag pair into a tri-state pointer.
func pairedBool(f *pflag.FlagSet, enable, disable string) *bool {
	if f.Changed(disable) {
		v := false
		return &v
	}
	if f.Changed(enable) {
		v := true
		return &v
	}
	return nil
}

// buildCommonOptions assembles CommonOptions from resolved cobra flags.
func buildCommonOptions(cmd *cobra.Command) model.CommonOptions {
	f := cmd.Flags()
	get := func(name string) string { v, _ := f.GetString(name); return v }
	getBool := func(name string) bool { v, _ := f.GetBool(name); return v }

	opts := model.CommonOptions{
		Mode:         model.LayoutMode(get("mode")),
		Theme:        get("theme"),
		AgentContext: get("agent-context"),
		Pager:        getBool("pager"),
		LineNumbers:  pairedBool(f, "line-numbers", "no-line-numbers"),
		WrapLines:    pairedBool(f, "wrap", "no-wrap"),
		HunkHeaders:  pairedBool(f, "hunk-headers", "no-hunk-headers"),
		AgentNotes:   pairedBool(f, "agent-notes", "no-agent-notes"),
	}
	if f.Lookup("watch") != nil {
		opts.Watch = getBool("watch")
	}
	if f.Lookup("exclude-untracked") != nil {
		opts.ExcludeUntracked = pairedBool(f, "exclude-untracked", "no-exclude-untracked")
	}
	return opts
}

// splitDashArgs returns positional args before `--` and pathspecs after it.
func splitDashArgs(cmd *cobra.Command, args []string) (positional, pathspecs []string) {
	dash := cmd.ArgsLenAtDash()
	if dash < 0 {
		return args, nil
	}
	return args[:dash], args[dash:]
}
