// Package paths resolves config, runtime, and bundled-asset locations.
package paths

import (
	"os"
	"path/filepath"
)

// UserConfigDir returns the per-user config directory for hunk
// ($XDG_CONFIG_HOME/hunk or $HOME/.config/hunk).
func UserConfigDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "hunk")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "hunk")
	}
	return ""
}

// UserConfigPath returns the per-user config.toml path.
func UserConfigPath() string {
	dir := UserConfigDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "config.toml")
}

// RepoConfigPath walks ancestors of cwd looking for .hunk/config.toml.
func RepoConfigPath(cwd string) string {
	dir := cwd
	for {
		candidate := filepath.Join(dir, ".hunk", "config.toml")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// RuntimeDir returns the directory used for daemon lock/metadata files.
func RuntimeDir() string {
	if rt := os.Getenv("XDG_RUNTIME_DIR"); rt != "" {
		return filepath.Join(rt, "hunk-mcp")
	}
	return filepath.Join(os.TempDir(), "hunk-mcp")
}

// BundledSkillPath returns the path to the bundled hunk-review skill file.
// It resolves relative to the executable so installed binaries find it,
// falling back to the repository copy during development.
func BundledSkillPath() string {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "skills", "hunk-review", "SKILL.md")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return filepath.Join(wd, "skills", "hunk-review", "SKILL.md")
}
