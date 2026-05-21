// Package config loads layered TOML configuration and resolves the effective
// view preferences for a command. Precedence (low to high): built-in defaults,
// user config, repo config, command-specific section, pager section, CLI flags.
package config

import (
	"os"

	"github.com/BurntSushi/toml"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/paths"
)

// section holds the keys that may appear at the top level, in a per-command
// table, or in the [pager] table. Pointer fields distinguish unset from false.
type section struct {
	Mode             *string `toml:"mode"`
	Vcs              *string `toml:"vcs"`
	Theme            *string `toml:"theme"`
	Watch            *bool   `toml:"watch"`
	ExcludeUntracked *bool   `toml:"exclude_untracked"`
	LineNumbers      *bool   `toml:"line_numbers"`
	WrapLines        *bool   `toml:"wrap_lines"`
	HunkHeaders      *bool   `toml:"hunk_headers"`
	AgentNotes       *bool   `toml:"agent_notes"`
	CopyDecorations  *bool   `toml:"copy_decorations"`
}

// file is one parsed config.toml: a base section plus named sub-tables.
type file struct {
	section
	Diff      *section `toml:"diff"`
	Show      *section `toml:"show"`
	StashShow *section `toml:"stash-show"`
	Patch     *section `toml:"patch"`
	Difftool  *section `toml:"difftool"`
	Pager     *section `toml:"pager"`
}

func loadFile(path string) (*file, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var f file
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// merge overlays src onto dst for any keys src sets.
func merge(dst *section, src *section) {
	if src == nil {
		return
	}
	if src.Mode != nil {
		dst.Mode = src.Mode
	}
	if src.Vcs != nil {
		dst.Vcs = src.Vcs
	}
	if src.Theme != nil {
		dst.Theme = src.Theme
	}
	if src.Watch != nil {
		dst.Watch = src.Watch
	}
	if src.ExcludeUntracked != nil {
		dst.ExcludeUntracked = src.ExcludeUntracked
	}
	if src.LineNumbers != nil {
		dst.LineNumbers = src.LineNumbers
	}
	if src.WrapLines != nil {
		dst.WrapLines = src.WrapLines
	}
	if src.HunkHeaders != nil {
		dst.HunkHeaders = src.HunkHeaders
	}
	if src.AgentNotes != nil {
		dst.AgentNotes = src.AgentNotes
	}
	if src.CopyDecorations != nil {
		dst.CopyDecorations = src.CopyDecorations
	}
}

func commandSection(f *file, kind string) *section {
	if f == nil {
		return nil
	}
	switch kind {
	case "diff", "vcs":
		return f.Diff
	case "show":
		return f.Show
	case "stash-show":
		return f.StashShow
	case "patch":
		return f.Patch
	case "difftool":
		return f.Difftool
	}
	return nil
}

// Resolve merges all config layers with the CLI options and returns the
// effective preferences. commandKind names the active command for section
// lookup; pager reports whether --pager (or the pager path) is active.
func Resolve(cwd, commandKind string, opts model.CommonOptions, pager bool) model.PersistedViewPreferences {
	merged := defaults()

	userFile, _ := loadFile(paths.UserConfigPath())
	repoFile, _ := loadFile(paths.RepoConfigPath(cwd))

	// Base sections.
	if userFile != nil {
		merge(&merged, &userFile.section)
	}
	if repoFile != nil {
		merge(&merged, &repoFile.section)
	}
	// Command-specific sections.
	merge(&merged, commandSection(userFile, commandKind))
	merge(&merged, commandSection(repoFile, commandKind))
	// Pager section only when pager mode is active.
	if pager {
		if userFile != nil {
			merge(&merged, userFile.Pager)
		}
		if repoFile != nil {
			merge(&merged, repoFile.Pager)
		}
	}
	// CLI flags win.
	merge(&merged, fromOptions(opts))

	return finalize(merged)
}

// defaults returns the built-in defaults as a fully-populated section.
func defaults() section {
	mode := string(model.LayoutAuto)
	theme := ""
	f := false
	t := true
	return section{
		Mode:             &mode,
		Theme:            &theme,
		Watch:            &f,
		ExcludeUntracked: &f,
		LineNumbers:      &t,
		WrapLines:        &f,
		HunkHeaders:      &t,
		AgentNotes:       &f,
		CopyDecorations:  &f,
	}
}

func fromOptions(o model.CommonOptions) *section {
	s := &section{}
	if o.Mode != "" {
		m := string(o.Mode)
		s.Mode = &m
	}
	if o.Vcs != "" {
		v := string(o.Vcs)
		s.Vcs = &v
	}
	if o.Theme != "" {
		s.Theme = &o.Theme
	}
	if o.Watch {
		w := true
		s.Watch = &w
	}
	s.ExcludeUntracked = o.ExcludeUntracked
	s.LineNumbers = o.LineNumbers
	s.WrapLines = o.WrapLines
	s.HunkHeaders = o.HunkHeaders
	s.AgentNotes = o.AgentNotes
	s.CopyDecorations = o.CopyDecorations
	return s
}

func finalize(s section) model.PersistedViewPreferences {
	deref := func(p *bool, def bool) bool {
		if p != nil {
			return *p
		}
		return def
	}
	mode := model.LayoutAuto
	if s.Mode != nil {
		mode = model.LayoutMode(*s.Mode)
	}
	theme := ""
	if s.Theme != nil {
		theme = *s.Theme
	}
	return model.PersistedViewPreferences{
		Mode:            mode,
		Theme:           theme,
		ShowLineNumbers: deref(s.LineNumbers, true),
		WrapLines:       deref(s.WrapLines, false),
		ShowHunkHeaders: deref(s.HunkHeaders, true),
		ShowAgentNotes:  deref(s.AgentNotes, false),
		CopyDecorations: deref(s.CopyDecorations, false),
	}
}

// ResolveVcs returns the configured VCS mode, or empty if unset (auto-detect).
func ResolveVcs(cwd string, opts model.CommonOptions) model.VcsMode {
	if opts.Vcs != "" {
		return opts.Vcs
	}
	for _, path := range []string{paths.RepoConfigPath(cwd), paths.UserConfigPath()} {
		if f, _ := loadFile(path); f != nil && f.Vcs != nil {
			return model.VcsMode(*f.Vcs)
		}
	}
	return ""
}

// ResolveExcludeUntracked returns the effective exclude-untracked setting.
func ResolveExcludeUntracked(cwd, commandKind string, opts model.CommonOptions) bool {
	prefs := mergedSection(cwd, commandKind, opts, false)
	if prefs.ExcludeUntracked != nil {
		return *prefs.ExcludeUntracked
	}
	return false
}

// ResolveWatch returns the effective watch setting.
func ResolveWatch(cwd, commandKind string, opts model.CommonOptions) bool {
	if opts.Watch {
		return true
	}
	prefs := mergedSection(cwd, commandKind, opts, false)
	if prefs.Watch != nil {
		return *prefs.Watch
	}
	return false
}

func mergedSection(cwd, commandKind string, opts model.CommonOptions, pager bool) section {
	merged := defaults()
	userFile, _ := loadFile(paths.UserConfigPath())
	repoFile, _ := loadFile(paths.RepoConfigPath(cwd))
	if userFile != nil {
		merge(&merged, &userFile.section)
	}
	if repoFile != nil {
		merge(&merged, &repoFile.section)
	}
	merge(&merged, commandSection(userFile, commandKind))
	merge(&merged, commandSection(repoFile, commandKind))
	if pager {
		if userFile != nil {
			merge(&merged, userFile.Pager)
		}
		if repoFile != nil {
			merge(&merged, repoFile.Pager)
		}
	}
	merge(&merged, fromOptions(opts))
	return merged
}
