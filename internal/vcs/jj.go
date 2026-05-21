package vcs

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/digni/ghunk/internal/model"
)

// JJAdapter drives review operations through the jujutsu (jj) CLI.
type JJAdapter struct{}

func (*JJAdapter) ID() model.VcsMode { return model.VcsJJ }
func (*JJAdapter) Name() string      { return "Jujutsu" }

func (*JJAdapter) Capabilities() Capabilities {
	return Capabilities{
		ReviewOperations: map[OperationKind]bool{
			OpWorkingTreeDiff: true,
			OpRevisionShow:    true,
		},
		StagedDiff:      false,
		WatchSignatures: true,
	}
}

func (*JJAdapter) Detect(cwd string) bool {
	dir := cwd
	for {
		if info, err := os.Stat(filepath.Join(dir, ".jj")); err == nil && info.IsDir() {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func runJJ(cwd string, args ...string) (string, error) {
	full := append([]string{"--no-pager", "--color", "never"}, args...)
	cmd := exec.Command("jj", full...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	return string(out), err
}

func (j *JJAdapter) root(cwd string) string {
	out, err := runJJ(cwd, "root")
	if err != nil {
		return cwd
	}
	return strings.TrimSpace(out)
}

func (j *JJAdapter) LoadReview(op Operation, ctx LoadContext) (PatchResult, error) {
	root := j.root(ctx.Cwd)
	switch op.Kind {
	case OpWorkingTreeDiff:
		if op.Staged {
			return PatchResult{}, fmt.Errorf("jujutsu has no staging area; --staged is unsupported")
		}
		args := []string{"diff", "--git"}
		if op.Range != "" {
			args = append(args, "-r", op.Range)
		}
		args = appendFilesets(args, op.Pathspecs)
		patch, err := runJJ(ctx.Cwd, args...)
		if err != nil {
			return PatchResult{}, err
		}
		return PatchResult{PatchText: patch, Title: "Working copy changes", SourceLabel: "jj diff", RepoRoot: root}, nil
	case OpRevisionShow:
		revset := op.Ref
		if revset == "" {
			revset = op.Range
		}
		if revset == "" {
			revset = "@"
		}
		args := []string{"diff", "--git", "-r", revset}
		args = appendFilesets(args, op.Pathspecs)
		patch, err := runJJ(ctx.Cwd, args...)
		if err != nil {
			return PatchResult{}, err
		}
		return PatchResult{PatchText: patch, Title: "Revision " + revset, SourceLabel: "jj diff -r " + revset, RepoRoot: root}, nil
	}
	return PatchResult{}, UnsupportedOperationError(j, op)
}

func (j *JJAdapter) WatchSignature(op Operation, ctx LoadContext) string {
	out, _ := runJJ(ctx.Cwd, "log", "-r", "@", "--no-graph", "-T", "change_id")
	return strings.TrimSpace(out)
}

func appendFilesets(args, filesets []string) []string {
	if len(filesets) == 0 {
		return args
	}
	args = append(args, "--")
	return append(args, filesets...)
}
