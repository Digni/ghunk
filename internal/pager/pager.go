// Package pager implements the `hunk pager` command: it detects whether stdin
// is a diff, renders it statically when stdout is a TTY, passes it through when
// piped, and falls back to a plain-text pager for non-diff input.
package pager

import (
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/digni/ghunk/internal/loader"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/render"
	"github.com/digni/ghunk/internal/theme"
	"github.com/mattn/go-isatty"
)

var (
	reDiffGit  = regexp.MustCompile(`(?m)^diff --git `)
	reMinus    = regexp.MustCompile(`(?m)^--- `)
	rePlus     = regexp.MustCompile(`(?m)^\+\+\+ `)
	reHunk     = regexp.MustCompile(`(?m)^@@ `)
	reHunkRecv = regexp.MustCompile(`(^|\s)g?hunk(\s|$)`)
)

// LooksLikePatch reports whether text resembles a unified diff.
func LooksLikePatch(text string) bool {
	if reDiffGit.MatchString(text) {
		return true
	}
	if reMinus.MatchString(text) && rePlus.MatchString(text) {
		return true
	}
	return reHunk.MatchString(text)
}

// Run executes pager mode given the parsed common options.
func Run(opts model.CommonOptions, cwd string) error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	text := string(data)

	stdoutTTY := isatty.IsTerminal(os.Stdout.Fd())

	if !LooksLikePatch(text) {
		return runPlainText(text, stdoutTTY)
	}

	if !stdoutTTY {
		// Passthrough: stdin is a diff but output is piped.
		_, err := os.Stdout.WriteString(text)
		return err
	}

	// Static diff render.
	boot, err := loader.LoadAppBootstrap(model.PatchCommandInput{Text: text, Options: opts}, cwd)
	if err != nil {
		return err
	}
	prefs := prefsFromBoot(boot)
	return RenderStaticBoot(boot, prefs, os.Stdout)
}

// RenderStaticBoot writes a colored, non-interactive diff for a loaded
// bootstrap using the resolved view preferences.
func RenderStaticBoot(boot model.AppBootstrap, prefs model.PersistedViewPreferences, w io.Writer) error {
	th := theme.Get(prefs.Theme)
	width := terminalWidth()
	mode := prefs.Mode
	if mode == "" || mode == model.LayoutAuto {
		mode = autoMode(width)
	}
	rows := render.BuildChangeset(boot.Changeset, th, render.Options{
		Mode:            mode,
		Width:           width,
		ShowLineNumbers: prefs.ShowLineNumbers,
		WrapLines:       prefs.WrapLines,
		ShowHunkHeaders: prefs.ShowHunkHeaders,
		ShowAgentNotes:  prefs.ShowAgentNotes,
	})
	var b strings.Builder
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(th.Text)).Render(boot.Changeset.Title)
	b.WriteString(title + "\n")
	for _, r := range rows {
		b.WriteString(r.Text + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// prefsFromBoot derives preferences directly from a bootstrap's initial state.
func prefsFromBoot(boot model.AppBootstrap) model.PersistedViewPreferences {
	th := boot.InitialTheme
	if th == "" {
		th = theme.DefaultThemeName
	}
	return model.PersistedViewPreferences{
		Mode:            boot.InitialMode,
		Theme:           th,
		ShowLineNumbers: boot.InitialShowLineNumbers,
		WrapLines:       boot.InitialWrapLines,
		ShowHunkHeaders: boot.InitialShowHunkHeaders,
		ShowAgentNotes:  boot.InitialShowAgentNotes,
	}
}

func runPlainText(text string, stdoutTTY bool) error {
	if !stdoutTTY {
		_, err := os.Stdout.WriteString(text)
		return err
	}
	pagerCmd := os.Getenv("HUNK_TEXT_PAGER")
	if pagerCmd == "" {
		pagerCmd = os.Getenv("PAGER")
	}
	if pagerCmd == "" || reHunkRecv.MatchString(pagerCmd) {
		pagerCmd = "less -R"
	}
	cmd := exec.Command("sh", "-c", pagerCmd)
	cmd.Stdin = strings.NewReader(text)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func terminalWidth() int {
	if w, _, err := termSize(); err == nil && w > 0 {
		return w
	}
	return 120
}

func autoMode(width int) model.LayoutMode {
	if width >= 160 {
		return model.LayoutSplit
	}
	return model.LayoutStack
}
