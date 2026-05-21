// Package vcs abstracts the version-control backends (git, jujutsu) that
// produce review patches from working trees, commits, and stashes.
package vcs

import (
	"fmt"

	"github.com/digni/ghunk/internal/model"
)

// OperationKind enumerates the review operations a backend may support.
type OperationKind string

const (
	OpWorkingTreeDiff OperationKind = "working-tree-diff"
	OpRevisionShow    OperationKind = "revision-show"
	OpStashShow       OperationKind = "stash-show"
)

// Operation is a resolved request derived from a CliInput.
type Operation struct {
	Kind      OperationKind
	Range     string
	Ref       string
	Staged    bool
	Pathspecs []string
	// ExcludeUntracked applies to working-tree diffs only.
	ExcludeUntracked bool
	Input            model.CliInput
}

// Capabilities describes what a backend supports.
type Capabilities struct {
	ReviewOperations map[OperationKind]bool
	StagedDiff       bool
	WatchSignatures  bool
}

// LoadContext carries per-call execution context.
type LoadContext struct {
	Cwd string
}

// PatchResult is the output of a review operation.
type PatchResult struct {
	PatchText      string
	Title          string
	SourceLabel    string
	RepoRoot       string
	UntrackedFiles []string
	ExtraFiles     []model.DiffFile
}

// Adapter is one VCS backend.
type Adapter interface {
	ID() model.VcsMode
	Name() string
	Capabilities() Capabilities
	// Detect returns true when cwd is inside a repo of this type.
	Detect(cwd string) bool
	LoadReview(op Operation, ctx LoadContext) (PatchResult, error)
	WatchSignature(op Operation, ctx LoadContext) string
}

// adapters are tried in this order during auto-detection (jj before git).
var adapters = []Adapter{&JJAdapter{}, &GitAdapter{}}

// Get returns the adapter for an explicit VCS mode, defaulting to git.
func Get(mode model.VcsMode) Adapter {
	switch mode {
	case model.VcsJJ:
		return &JJAdapter{}
	default:
		return &GitAdapter{}
	}
}

// Detect picks a backend by walking up from cwd; jj wins ties.
func Detect(cwd string) Adapter {
	for _, a := range adapters {
		if a.Detect(cwd) {
			return a
		}
	}
	return &GitAdapter{}
}

// Resolve returns the adapter for an explicit mode, or auto-detects.
func Resolve(mode model.VcsMode, cwd string) Adapter {
	if mode != "" {
		return Get(mode)
	}
	return Detect(cwd)
}

// OperationFromInput maps a CliInput into a backend operation.
func OperationFromInput(input model.CliInput) Operation {
	switch in := input.(type) {
	case model.VcsCommandInput:
		kind := OpWorkingTreeDiff
		if in.Range != "" {
			kind = OpRevisionShow
		}
		excl := false
		if in.Options.ExcludeUntracked != nil {
			excl = *in.Options.ExcludeUntracked
		}
		return Operation{
			Kind:             kind,
			Range:            in.Range,
			Staged:           in.Staged,
			Pathspecs:        in.Pathspecs,
			ExcludeUntracked: excl,
			Input:            input,
		}
	case model.ShowCommandInput:
		return Operation{Kind: OpRevisionShow, Ref: in.Ref, Pathspecs: in.Pathspecs, Input: input}
	case model.StashShowCommandInput:
		return Operation{Kind: OpStashShow, Ref: in.Ref, Input: input}
	}
	return Operation{Kind: OpWorkingTreeDiff, Input: input}
}

// UnsupportedOperationError reports an operation a backend cannot perform.
func UnsupportedOperationError(a Adapter, op Operation) error {
	return fmt.Errorf("%s does not support the %q review operation", a.Name(), op.Kind)
}
