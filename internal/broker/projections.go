package broker

import (
	"fmt"
	"os"

	"github.com/digni/ghunk/internal/wire"
)

func pid() int { return os.Getpid() }

func errUnknownAction(action string) error {
	return fmt.Errorf("unknown broker action: %q", action)
}

// listed projects a session entry into its list/get summary.
func listed(e *sessionEntry) wire.ListedSession {
	return wire.ListedSession{
		SessionID:   e.registration.SessionID,
		PID:         e.registration.PID,
		Cwd:         e.registration.Cwd,
		RepoRoot:    e.registration.RepoRoot,
		Title:       e.registration.Info.Title,
		SourceLabel: e.registration.Info.SourceLabel,
		InputKind:   e.registration.Info.InputKind,
		FileCount:   len(e.registration.Info.Files),
		LaunchedAt:  e.registration.LaunchedAt,
		UpdatedAt:   e.snapshot.UpdatedAt,
	}
}

// buildContext returns the currently-selected file and hunk for a session.
func buildContext(e *sessionEntry) map[string]any {
	st := e.snapshot.State
	return map[string]any{
		"sessionId":         e.registration.SessionID,
		"selectedFileId":    st.SelectedFileID,
		"selectedFilePath":  st.SelectedFilePath,
		"selectedHunkIndex": st.SelectedHunkIndex,
		"oldRange":          st.SelectedHunkOldRange,
		"newRange":          st.SelectedHunkNewRange,
		"showAgentNotes":    st.ShowAgentNotes,
	}
}

// buildReview exports the file model, optionally with patch text and notes.
func buildReview(e *sessionEntry, includePatch, includeNotes bool) map[string]any {
	files := make([]map[string]any, 0, len(e.registration.Info.Files))
	for _, f := range e.registration.Info.Files {
		entry := map[string]any{
			"id":        f.ID,
			"path":      f.Path,
			"additions": f.Additions,
			"deletions": f.Deletions,
			"hunkCount": f.HunkCount,
		}
		if f.PreviousPath != "" {
			entry["previousPath"] = f.PreviousPath
		}
		if includePatch {
			entry["patch"] = f.Patch
		}
		files = append(files, entry)
	}
	review := map[string]any{
		"sessionId":   e.registration.SessionID,
		"title":       e.registration.Info.Title,
		"sourceLabel": e.registration.Info.SourceLabel,
		"files":       files,
	}
	if includeNotes {
		review["liveComments"] = e.snapshot.State.LiveComments
		review["reviewNotes"] = e.snapshot.State.ReviewNotes
	}
	return review
}

// listComments filters a session's notes by file and type.
func listComments(e *sessionEntry, filePath, typ string) any {
	st := e.snapshot.State
	if typ == "ai" || typ == "agent" || typ == "user" || typ == "all" {
		var notes []wire.ReviewNote
		for _, n := range st.ReviewNotes {
			if filePath != "" && n.FilePath != filePath {
				continue
			}
			if typ != "all" && typ != "" && n.Source != typ {
				continue
			}
			notes = append(notes, n)
		}
		return notes
	}
	// Default ("live") returns live comments.
	var live []wire.LiveComment
	for _, c := range st.LiveComments {
		if filePath != "" && c.FilePath != filePath {
			continue
		}
		live = append(live, c)
	}
	return live
}
