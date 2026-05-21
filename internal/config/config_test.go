package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/digni/ghunk/internal/model"
)

func TestResolveLayering(t *testing.T) {
	dir := t.TempDir()
	// User config sets a theme; repo config overrides line_numbers; a [diff]
	// section narrows it further; CLI flags win over everything.
	xdg := filepath.Join(dir, "xdg")
	os.MkdirAll(filepath.Join(xdg, "ghunk"), 0o755)
	os.WriteFile(filepath.Join(xdg, "ghunk", "config.toml"), []byte(`
theme = "midnight"
line_numbers = true
mode = "split"
`), 0o644)

	repo := filepath.Join(dir, "repo")
	os.MkdirAll(filepath.Join(repo, ".ghunk"), 0o755)
	os.WriteFile(filepath.Join(repo, ".ghunk", "config.toml"), []byte(`
line_numbers = false
[diff]
wrap_lines = true
`), 0o644)

	t.Setenv("XDG_CONFIG_HOME", xdg)

	prefs := Resolve(repo, "diff", model.CommonOptions{}, false)
	if prefs.Theme != "midnight" {
		t.Errorf("theme = %q, want midnight (from user config)", prefs.Theme)
	}
	if prefs.ShowLineNumbers {
		t.Errorf("line numbers should be false (repo config overrides user)")
	}
	if !prefs.WrapLines {
		t.Errorf("wrap lines should be true (from [diff] section)")
	}
	if prefs.Mode != model.LayoutSplit {
		t.Errorf("mode = %q, want split", prefs.Mode)
	}

	// CLI flag overrides everything.
	on := true
	prefs = Resolve(repo, "diff", model.CommonOptions{LineNumbers: &on, Theme: "ember"}, false)
	if !prefs.ShowLineNumbers {
		t.Errorf("CLI --line-numbers should win")
	}
	if prefs.Theme != "ember" {
		t.Errorf("CLI --theme should win, got %q", prefs.Theme)
	}
}
