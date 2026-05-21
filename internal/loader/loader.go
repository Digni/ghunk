// Package loader resolves a parsed CliInput into a fully populated
// AppBootstrap by invoking the right VCS/file/patch source and normalizing it
// into the shared Changeset model.
package loader

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/digni/ghunk/internal/diffparse"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/vcs"
)

// LoadAppBootstrap is the top-level entry: input -> bootstrap.
func LoadAppBootstrap(input model.CliInput, cwd string) (model.AppBootstrap, error) {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	opts := input.Opts()
	agentCtx, err := LoadAgentContext(opts.AgentContext, cwd)
	if err != nil {
		return model.AppBootstrap{}, err
	}

	var changeset model.Changeset
	switch in := input.(type) {
	case model.VcsCommandInput, model.ShowCommandInput, model.StashShowCommandInput:
		changeset, err = loadVcsChangeset(input, agentCtx, cwd)
	case model.FileCommandInput:
		changeset, err = loadFileDiffChangeset(in.Left, in.Right, "", false, agentCtx, cwd)
	case model.DiffToolCommandInput:
		display := in.Path
		changeset, err = loadFileDiffChangeset(in.Left, in.Right, display, true, agentCtx, cwd)
	case model.PatchCommandInput:
		changeset, err = loadPatchChangeset(in, agentCtx, cwd)
	default:
		err = fmt.Errorf("unsupported input kind %T", input)
	}
	if err != nil {
		return model.AppBootstrap{}, err
	}

	changeset.Files = orderDiffFiles(changeset.Files, agentCtx)

	boot := model.AppBootstrap{
		Input:                  input,
		Changeset:              changeset,
		InitialMode:            orDefaultMode(opts.Mode),
		InitialTheme:           opts.Theme,
		InitialShowLineNumbers: derefBool(opts.LineNumbers, true),
		InitialWrapLines:       derefBool(opts.WrapLines, false),
		InitialShowHunkHeaders: derefBool(opts.HunkHeaders, true),
		InitialShowAgentNotes:  derefBool(opts.AgentNotes, false),
		InitialCopyDecorations: derefBool(opts.CopyDecorations, false),
	}
	return boot, nil
}

func orDefaultMode(m model.LayoutMode) model.LayoutMode {
	if m == "" {
		return model.LayoutAuto
	}
	return m
}

func derefBool(p *bool, def bool) bool {
	if p != nil {
		return *p
	}
	return def
}

// normalizePatchChangeset parses raw patch text into a Changeset.
func normalizePatchChangeset(patchText, title, sourceLabel string, agentCtx *model.AgentContext) model.Changeset {
	id := fmt.Sprintf("changeset:%d", time.Now().UnixNano())
	parsed := diffparse.Parse(patchText)
	files := make([]model.DiffFile, 0, len(parsed))
	for i, pf := range parsed {
		files = append(files, buildDiffFile(pf.Metadata, pf.Patch, i, sourceLabel, agentCtx, buildOpts{
			isBinary: pf.IsBinary,
		}))
	}
	var summary string
	if len(files) == 0 {
		summary = patchText
	}
	return model.Changeset{
		ID:           id,
		SourceLabel:  sourceLabel,
		Title:        title,
		Summary:      summary,
		AgentSummary: agentSummary(agentCtx),
		Files:        files,
	}
}

func agentSummary(ctx *model.AgentContext) string {
	if ctx == nil {
		return ""
	}
	return ctx.Summary
}

// loadVcsChangeset builds a changeset from a git/jj review operation.
func loadVcsChangeset(input model.CliInput, agentCtx *model.AgentContext, cwd string) (model.Changeset, error) {
	mode := input.Opts().Vcs
	adapter := vcs.Resolve(mode, cwd)
	op := vcs.OperationFromInput(input)

	if !adapter.Capabilities().ReviewOperations[op.Kind] {
		return model.Changeset{}, vcs.UnsupportedOperationError(adapter, op)
	}

	result, err := adapter.LoadReview(op, vcs.LoadContext{Cwd: cwd})
	if err != nil {
		return model.Changeset{}, err
	}

	changeset := normalizePatchChangeset(result.PatchText, result.Title, result.SourceLabel, agentCtx)

	// Append untracked files for plain working-tree diffs.
	if op.Kind == vcs.OpWorkingTreeDiff && len(result.UntrackedFiles) > 0 {
		git, _ := adapter.(*vcs.GitAdapter)
		base := len(changeset.Files)
		for i, file := range result.UntrackedFiles {
			df := buildUntrackedDiffFile(git, file, base+i, result.RepoRoot, cwd, result.SourceLabel, agentCtx)
			changeset.Files = append(changeset.Files, df)
		}
	}
	return changeset, nil
}

const (
	largeDiffMaxBytes = 1_000_000
	largeDiffMaxLines = 20_000
)

// buildUntrackedDiffFile synthesizes a reviewable diff for an untracked file.
func buildUntrackedDiffFile(git *vcs.GitAdapter, file string, index int, repoRoot, cwd, sourcePrefix string, agentCtx *model.AgentContext) model.DiffFile {
	abs := filepath.Join(repoRoot, file)
	if info, err := os.Stat(abs); err == nil && info.Size() > largeDiffMaxBytes {
		stats := model.Stats{Additions: 0}
		return buildDiffFile(skippedLargeMetadata(file, model.ChangeNew), "", index, sourcePrefix, agentCtx, buildOpts{
			isTooLarge: true, isUntracked: true, stats: &stats, statsTruncated: true,
		})
	}
	if isProbablyBinaryFile(abs) {
		return buildDiffFile(skippedBinaryMetadata(file, model.ChangeNew), "", index, sourcePrefix, agentCtx, buildOpts{
			isBinary: true, isUntracked: true,
		})
	}
	patch := ""
	if git != nil {
		patch = git.UntrackedFilePatch(cwd, file)
	}
	parsed := diffparse.Parse(patch)
	if len(parsed) == 1 {
		meta := parsed[0].Metadata
		meta.Name = file
		meta.PrevName = ""
		return buildDiffFile(meta, parsed[0].Patch, index, sourcePrefix, agentCtx, buildOpts{isUntracked: true})
	}
	return buildDiffFile(skippedLargeMetadata(file, model.ChangeNew), patch, index, sourcePrefix, agentCtx, buildOpts{isUntracked: true})
}

// loadFileDiffChangeset diffs two concrete files on disk.
func loadFileDiffChangeset(left, right, displayPath string, isDifftool bool, agentCtx *model.AgentContext, cwd string) (model.Changeset, error) {
	leftPath := resolveCwd(cwd, left)
	rightPath := resolveCwd(cwd, right)
	if displayPath == "" {
		displayPath = basename(right)
	}

	sourceLabel := "file compare"
	title := displayPath
	if isDifftool {
		sourceLabel = "git difftool"
		title = "git difftool: " + displayPath
	} else if left != right {
		title = basename(left) + " ↔ " + basename(right)
	}

	if isProbablyBinaryFile(leftPath) || isProbablyBinaryFile(rightPath) {
		changeType := model.ChangeChange
		if leftPath == "/dev/null" {
			changeType = model.ChangeNew
		} else if rightPath == "/dev/null" {
			changeType = model.ChangeDeleted
		}
		df := buildDiffFile(skippedBinaryMetadata(displayPath, changeType),
			fmt.Sprintf("Binary file skipped: %s ↔ %s\n", basename(left), basename(right)),
			0, displayPath, agentCtx, buildOpts{previousPath: basename(left), isBinary: true})
		return model.Changeset{ID: "pair:" + displayPath, SourceLabel: sourceLabel, Title: title, AgentSummary: agentSummary(agentCtx), Files: []model.DiffFile{df}}, nil
	}

	leftText, err := os.ReadFile(leftPath)
	if err != nil {
		return model.Changeset{}, err
	}
	rightText, err := os.ReadFile(rightPath)
	if err != nil {
		return model.Changeset{}, err
	}

	patch := diffparse.TwoFileUnified(displayPath, string(leftText), string(rightText))
	parsed := diffparse.Parse(patch)
	var meta model.FileDiffMetadata
	if len(parsed) == 1 {
		meta = parsed[0].Metadata
	} else {
		meta = model.FileDiffMetadata{Name: displayPath, Type: model.ChangeChange}
	}
	meta.Name = displayPath
	df := buildDiffFile(meta, patch, 0, displayPath, agentCtx, buildOpts{previousPath: basename(left)})
	return model.Changeset{ID: "pair:" + displayPath, SourceLabel: sourceLabel, Title: title, AgentSummary: agentSummary(agentCtx), Files: []model.DiffFile{df}}, nil
}

// loadPatchChangeset reads patch text from a file, stdin, or inline text.
func loadPatchChangeset(in model.PatchCommandInput, agentCtx *model.AgentContext, cwd string) (model.Changeset, error) {
	var patchText string
	switch {
	case in.Text != "":
		patchText = in.Text
	case in.File == "" || in.File == "-":
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return model.Changeset{}, err
		}
		patchText = string(data)
	default:
		data, err := os.ReadFile(resolveCwd(cwd, in.File))
		if err != nil {
			return model.Changeset{}, err
		}
		patchText = string(data)
	}

	label := "stdin patch"
	if in.File != "" && in.File != "-" {
		label = in.File
	}
	return normalizePatchChangeset(patchText, "Patch review: "+basename(label), label, agentCtx), nil
}

// orderDiffFiles reorders files to follow agent-context narrative order.
func orderDiffFiles(files []model.DiffFile, ctx *model.AgentContext) []model.DiffFile {
	if ctx == nil || len(ctx.Files) == 0 {
		return files
	}
	rank := map[string]int{}
	for i, f := range ctx.Files {
		if _, ok := rank[f.Path]; !ok {
			rank[f.Path] = i
		}
	}
	type entry struct {
		file  model.DiffFile
		index int
		rank  float64
	}
	entries := make([]entry, len(files))
	for i, f := range files {
		r := math.Inf(1)
		for _, p := range []string{f.Path, f.PreviousPath} {
			if p == "" {
				continue
			}
			if v, ok := rank[p]; ok && float64(v) < r {
				r = float64(v)
			}
		}
		entries[i] = entry{file: f, index: i, rank: r}
	}
	sort.SliceStable(entries, func(a, b int) bool {
		if entries[a].rank != entries[b].rank {
			return entries[a].rank < entries[b].rank
		}
		return entries[a].index < entries[b].index
	})
	out := make([]model.DiffFile, len(entries))
	for i, e := range entries {
		out[i] = e.file
	}
	return out
}

func resolveCwd(cwd, path string) string {
	if path == "/dev/null" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(cwd, path)
}
