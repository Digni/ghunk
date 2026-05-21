package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/digni/ghunk/internal/model"
)

// GitAdapter drives review operations through the git CLI.
type GitAdapter struct{}

func (*GitAdapter) ID() model.VcsMode { return model.VcsGit }
func (*GitAdapter) Name() string      { return "Git" }

func (*GitAdapter) Capabilities() Capabilities {
	return Capabilities{
		ReviewOperations: map[OperationKind]bool{
			OpWorkingTreeDiff: true,
			OpRevisionShow:    true,
			OpStashShow:       true,
		},
		StagedDiff:      true,
		WatchSignatures: true,
	}
}

func (*GitAdapter) Detect(cwd string) bool {
	dir := cwd
	for {
		if info, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			_ = info
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// normalizedPrefixArgs forces stable a/ b/ diff prefixes.
var normalizedPrefixArgs = []string{
	"-c", "diff.noprefix=false",
	"-c", "diff.mnemonicPrefix=false",
	"-c", "diff.srcPrefix=a/",
	"-c", "diff.dstPrefix=b/",
}

func runGit(cwd string, args ...string) (string, error) {
	cmd := exec.Command("git", append(normalizedPrefixArgs, args...)...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	return string(out), err
}

func (g *GitAdapter) repoRoot(cwd string) string {
	out, err := runGit(cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return cwd
	}
	return strings.TrimSpace(out)
}

func (g *GitAdapter) LoadReview(op Operation, ctx LoadContext) (PatchResult, error) {
	root := g.repoRoot(ctx.Cwd)
	switch op.Kind {
	case OpWorkingTreeDiff:
		return g.loadWorkingTree(op, ctx, root)
	case OpRevisionShow:
		return g.loadShow(op, ctx, root)
	case OpStashShow:
		return g.loadStash(op, ctx, root)
	}
	return PatchResult{}, UnsupportedOperationError(g, op)
}

func (g *GitAdapter) loadWorkingTree(op Operation, ctx LoadContext, root string) (PatchResult, error) {
	args := []string{"diff", "--no-ext-diff", "--find-renames", "--no-color"}
	if op.Staged {
		args = append(args, "--staged")
	}
	if op.Range != "" {
		args = append(args, op.Range)
	}
	args = appendPathspecs(args, op.Pathspecs)

	patch, err := runGit(ctx.Cwd, args...)
	if err != nil {
		return PatchResult{}, err
	}

	title := "Working tree changes"
	label := "git diff"
	if op.Staged {
		title, label = "Staged changes", "git diff --staged"
	}

	result := PatchResult{PatchText: patch, Title: title, SourceLabel: label, RepoRoot: root}

	// Untracked files only for plain working-tree diffs (not staged/range).
	if !op.Staged && op.Range == "" && !op.ExcludeUntracked {
		result.UntrackedFiles = g.untrackedFiles(ctx.Cwd, op.Pathspecs)
	}
	return result, nil
}

func (g *GitAdapter) loadShow(op Operation, ctx LoadContext, root string) (PatchResult, error) {
	ref := op.Ref
	if ref == "" {
		ref = op.Range
	}
	args := []string{"show", "--format=", "--no-ext-diff", "--find-renames", "--no-color"}
	if ref != "" {
		args = append(args, ref)
	}
	args = appendPathspecs(args, op.Pathspecs)
	patch, err := runGit(ctx.Cwd, args...)
	if err != nil {
		return PatchResult{}, err
	}
	label := ref
	if label == "" {
		label = "HEAD"
	}
	return PatchResult{
		PatchText:   patch,
		Title:       "Commit " + label,
		SourceLabel: "git show " + label,
		RepoRoot:    root,
	}, nil
}

func (g *GitAdapter) loadStash(op Operation, ctx LoadContext, root string) (PatchResult, error) {
	args := []string{"stash", "show", "-p", "--no-ext-diff", "--find-renames", "--no-color"}
	if op.Ref != "" {
		args = append(args, op.Ref)
	}
	patch, err := runGit(ctx.Cwd, args...)
	if err != nil {
		return PatchResult{}, err
	}
	label := op.Ref
	if label == "" {
		label = "stash@{0}"
	}
	return PatchResult{
		PatchText:   patch,
		Title:       "Stash " + label,
		SourceLabel: "git stash show " + label,
		RepoRoot:    root,
	}, nil
}

// untrackedFiles lists untracked working-tree files via porcelain status.
func (g *GitAdapter) untrackedFiles(cwd string, pathspecs []string) []string {
	args := []string{"status", "--porcelain=v1", "-z", "--untracked-files=all"}
	args = appendPathspecs(args, pathspecs)
	out, err := runGit(cwd, args...)
	if err != nil {
		return nil
	}
	var files []string
	for _, entry := range strings.Split(out, "\x00") {
		if len(entry) < 4 {
			continue
		}
		if entry[0] == '?' && entry[1] == '?' {
			path := entry[3:]
			if strings.HasSuffix(path, "/") {
				continue // skip directories
			}
			files = append(files, path)
		}
	}
	return files
}

// UntrackedFilePatch synthesizes a unified diff for one untracked file.
func (g *GitAdapter) UntrackedFilePatch(cwd, file string) string {
	// git diff --no-index exits non-zero when files differ; capture output anyway.
	cmd := exec.Command("git", append(normalizedPrefixArgs,
		"diff", "--no-ext-diff", "--no-color", "--no-index", "/dev/null", file)...)
	cmd.Dir = cwd
	out, _ := cmd.Output()
	return string(out)
}

func (g *GitAdapter) WatchSignature(op Operation, ctx LoadContext) string {
	// HEAD ref + index mtime is a cheap-enough change signature.
	head, _ := runGit(ctx.Cwd, "rev-parse", "HEAD")
	status, _ := runGit(ctx.Cwd, "status", "--porcelain=v1", "-z")
	return strings.TrimSpace(head) + "|" + status
}

func appendPathspecs(args, pathspecs []string) []string {
	if len(pathspecs) == 0 {
		return args
	}
	args = append(args, "--")
	return append(args, pathspecs...)
}
