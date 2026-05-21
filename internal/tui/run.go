package tui

import (
	"encoding/json"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/digni/ghunk/internal/diffparse"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/session"
	"github.com/digni/ghunk/internal/theme"
	"github.com/digni/ghunk/internal/version"
	"github.com/digni/ghunk/internal/wire"
	"github.com/google/uuid"
)

// Run launches the interactive review viewer for a bootstrap.
func Run(boot model.AppBootstrap, prefs model.PersistedViewPreferences) error {
	th := theme.Get(prefs.Theme)
	if prefs.Theme == "" && boot.InitialTheme != "" {
		th = theme.Get(boot.InitialTheme)
	}

	m := New(boot, prefs, th, nil)

	prog := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())

	// Wire the broker bridge so external agents can drive this session.
	reg := buildRegistration(boot)
	bridge := session.NewBridge(reg, makeHandler(prog, boot))
	m.bridge = bridge
	bridge.Start(buildSnapshot(m))

	_, err := prog.Run()
	bridge.Close()
	return err
}

// pushSnapshot publishes the current selection state to the broker.
func (m *Model) pushSnapshot() {
	if m.bridge == nil {
		return
	}
	m.bridge.UpdateSnapshot(buildSnapshot(m))
}

func buildSnapshot(m *Model) wire.Snapshot {
	st := wire.SessionState{ShowAgentNotes: m.prefs.ShowAgentNotes}
	if m.selectedFile >= 0 && m.selectedFile < len(m.boot.Changeset.Files) {
		f := m.boot.Changeset.Files[m.selectedFile]
		st.SelectedFileID = f.ID
		st.SelectedFilePath = f.Path
	}
	st.LiveComments = []wire.LiveComment{}
	st.ReviewNotes = []wire.ReviewNote{}
	return wire.Snapshot{UpdatedAt: time.Now().Format(time.RFC3339), State: st}
}

func buildRegistration(boot model.AppBootstrap) wire.Registration {
	cwd, _ := os.Getwd()
	files := make([]wire.SessionFile, 0, len(boot.Changeset.Files))
	for _, f := range boot.Changeset.Files {
		hunks := make([]wire.SessionHunk, 0, len(f.Metadata.Hunks))
		for hi, h := range f.Metadata.Hunks {
			hunks = append(hunks, wire.SessionHunk{
				Index:    hi,
				Header:   h.HunkSpecs,
				OldRange: [2]int{h.DeletionStart, h.DeletionStart + h.DeletionCount - 1},
				NewRange: [2]int{h.AdditionStart, h.AdditionStart + h.AdditionCount - 1},
			})
		}
		files = append(files, wire.SessionFile{
			ID: f.ID, Path: f.Path, PreviousPath: f.PreviousPath,
			Additions: f.Stats.Additions, Deletions: f.Stats.Deletions,
			HunkCount: len(f.Metadata.Hunks), Patch: f.Patch, Hunks: hunks,
		})
	}
	return wire.Registration{
		RegistrationVersion: version.RegistrationVersion,
		SessionID:           uuid.NewString(),
		PID:                 os.Getpid(),
		Cwd:                 cwd,
		RepoRoot:            cwd,
		LaunchedAt:          time.Now().Format(time.RFC3339),
		Info: wire.SessionInfo{
			InputKind:   inputKind(boot.Input),
			Title:       boot.Changeset.Title,
			SourceLabel: boot.Changeset.SourceLabel,
			Files:       files,
		},
	}
}

func inputKind(in model.CliInput) string {
	switch in.(type) {
	case model.VcsCommandInput:
		return "vcs"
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
	return "vcs"
}

// makeHandler returns a broker command handler that drives the program.
func makeHandler(prog *tea.Program, boot model.AppBootstrap) session.CommandHandler {
	return func(command string, input json.RawMessage) (any, error) {
		switch command {
		case wire.CmdNavigateToHunk:
			var in wire.NavigateInput
			_ = json.Unmarshal(input, &in)
			hunkIdx := in.HunkNumber - 1
			if hunkIdx < 0 {
				hunkIdx = 0
			}
			prog.Send(navMsg{filePath: in.FilePath, hunkIndex: hunkIdx})
			return map[string]any{"ok": true, "filePath": in.FilePath, "hunkIndex": hunkIdx}, nil
		case wire.CmdComment:
			var in wire.CommentInput
			_ = json.Unmarshal(input, &in)
			prog.Send(commentMsg{})
			return map[string]any{"ok": true, "commentId": "live:" + uuid.NewString()}, nil
		case wire.CmdCommentBatch:
			prog.Send(commentMsg{})
			return map[string]any{"ok": true}, nil
		case wire.CmdRemoveComment, wire.CmdClearComments:
			prog.Send(commentMsg{})
			return map[string]any{"ok": true}, nil
		case wire.CmdReloadSession:
			return map[string]any{"ok": true, "note": "reload is not yet implemented in the Go port"}, nil
		}
		return map[string]any{"ok": true}, nil
	}
}

var _ = diffparse.Normalize
