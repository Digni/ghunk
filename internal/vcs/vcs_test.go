package vcs

import (
	"testing"

	"github.com/digni/ghunk/internal/model"
)

func TestOperationFromInput(t *testing.T) {
	excl := true
	op := OperationFromInput(model.VcsCommandInput{Staged: true, Options: model.CommonOptions{ExcludeUntracked: &excl}})
	if op.Kind != OpWorkingTreeDiff || !op.Staged || !op.ExcludeUntracked {
		t.Errorf("staged working-tree op mismatch: %+v", op)
	}

	op = OperationFromInput(model.VcsCommandInput{Range: "main...feature"})
	if op.Kind != OpRevisionShow || op.Range != "main...feature" {
		t.Errorf("range op should be revision-show: %+v", op)
	}

	op = OperationFromInput(model.ShowCommandInput{Ref: "HEAD~1"})
	if op.Kind != OpRevisionShow || op.Ref != "HEAD~1" {
		t.Errorf("show op mismatch: %+v", op)
	}

	op = OperationFromInput(model.StashShowCommandInput{Ref: "stash@{1}"})
	if op.Kind != OpStashShow || op.Ref != "stash@{1}" {
		t.Errorf("stash op mismatch: %+v", op)
	}
}

func TestGitCapabilities(t *testing.T) {
	g := &GitAdapter{}
	caps := g.Capabilities()
	if !caps.ReviewOperations[OpStashShow] || !caps.StagedDiff {
		t.Errorf("git should support stash show and staged diff")
	}
	j := &JJAdapter{}
	if j.Capabilities().StagedDiff {
		t.Errorf("jj must not advertise staged diff")
	}
	if j.Capabilities().ReviewOperations[OpStashShow] {
		t.Errorf("jj must not advertise stash show")
	}
}

func TestResolveExplicitMode(t *testing.T) {
	if Resolve(model.VcsJJ, ".").ID() != model.VcsJJ {
		t.Errorf("explicit jj mode not honored")
	}
	if Resolve(model.VcsGit, ".").ID() != model.VcsGit {
		t.Errorf("explicit git mode not honored")
	}
}
