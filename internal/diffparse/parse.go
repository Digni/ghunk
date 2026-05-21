package diffparse

import (
	"strconv"
	"strings"

	"github.com/digni/ghunk/internal/model"
)

// ParsedFile pairs parsed metadata with the raw per-file patch slice.
type ParsedFile struct {
	Metadata model.FileDiffMetadata
	Patch    string
	IsBinary bool
}

// Parse splits a (possibly multi-file) unified diff and parses each file.
func Parse(patch string) []ParsedFile {
	norm := Normalize(patch)
	chunks := SplitIntoFileChunks(norm)
	out := make([]ParsedFile, 0, len(chunks))
	for _, chunk := range chunks {
		pf := parseFileChunk(chunk)
		out = append(out, pf)
	}
	return out
}

// parseHunkHeader extracts the four numbers and trailing context from an
// "@@ -a,b +c,d @@ ctx" line. Counts default to 1 when omitted.
func parseHunkHeader(line string) (oldStart, oldCount, newStart, newCount int, context string, ok bool) {
	if !strings.HasPrefix(line, "@@") {
		return
	}
	rest := line[2:]
	end := strings.Index(rest, "@@")
	if end == -1 {
		return
	}
	ranges := strings.TrimSpace(rest[:end])
	context = strings.TrimSpace(rest[end+2:])

	fields := strings.Fields(ranges)
	if len(fields) < 2 {
		return
	}
	parseRange := func(s string) (start, count int, good bool) {
		s = strings.TrimLeft(s, "-+")
		if comma := strings.IndexByte(s, ','); comma != -1 {
			start, err1 := strconv.Atoi(s[:comma])
			count, err2 := strconv.Atoi(s[comma+1:])
			if err1 != nil || err2 != nil {
				return 0, 0, false
			}
			return start, count, true
		}
		start, err := strconv.Atoi(s)
		if err != nil {
			return 0, 0, false
		}
		return start, 1, true
	}
	var g1, g2 bool
	oldStart, oldCount, g1 = parseRange(fields[0])
	newStart, newCount, g2 = parseRange(fields[1])
	ok = g1 && g2
	return
}

// parseFileChunk parses one file's worth of unified diff.
func parseFileChunk(chunk string) ParsedFile {
	lines := strings.Split(chunk, "\n")
	meta := model.FileDiffMetadata{Type: model.ChangeChange}
	pf := ParsedFile{Patch: chunk}

	var (
		curHunk    *model.Hunk
		oldLine    int
		newLine    int
		sawNewFile bool
		sawDeleted bool
		sawRename  bool
		minusPath  string
		plusPath   string
		gitOld     string
		gitNew     string
	)

	flush := func() {
		if curHunk != nil {
			meta.Hunks = append(meta.Hunks, *curHunk)
			curHunk = nil
		}
	}

	for _, raw := range lines {
		switch {
		case strings.HasPrefix(raw, "diff --git "):
			gitOld, gitNew = parseGitHeaderPaths(raw)
		case strings.HasPrefix(raw, "new file mode"):
			sawNewFile = true
		case strings.HasPrefix(raw, "deleted file mode"):
			sawDeleted = true
		case strings.HasPrefix(raw, "rename from "):
			sawRename = true
			meta.PrevName = strings.TrimPrefix(raw, "rename from ")
		case strings.HasPrefix(raw, "rename to "):
			meta.Name = strings.TrimPrefix(raw, "rename to ")
		case strings.HasPrefix(raw, "Binary files ") || strings.HasPrefix(raw, "GIT binary patch"):
			pf.IsBinary = true
		case strings.HasPrefix(raw, "--- "):
			minusPath = stripDiffPathPrefix(strings.TrimPrefix(raw, "--- "))
		case strings.HasPrefix(raw, "+++ "):
			plusPath = stripDiffPathPrefix(strings.TrimPrefix(raw, "+++ "))
		case strings.HasPrefix(raw, "@@"):
			flush()
			os, oc, ns, nc, ctx, ok := parseHunkHeader(raw)
			if !ok {
				continue
			}
			curHunk = &model.Hunk{
				DeletionStart: os,
				DeletionCount: oc,
				AdditionStart: ns,
				AdditionCount: nc,
				HunkSpecs:     hunkSpec(raw),
				HunkContext:   ctx,
			}
			oldLine = os
			newLine = ns
		case strings.HasPrefix(raw, "\\"):
			// "\ No newline at end of file" — ignore for line tracking.
		default:
			if curHunk == nil {
				continue
			}
			if raw == "" {
				continue
			}
			switch raw[0] {
			case '+':
				curHunk.Lines = append(curHunk.Lines, model.DiffLine{
					Kind: model.LineAddition, Text: raw[1:], NewLineNumber: newLine,
				})
				newLine++
			case '-':
				curHunk.Lines = append(curHunk.Lines, model.DiffLine{
					Kind: model.LineDeletion, Text: raw[1:], OldLineNumber: oldLine,
				})
				oldLine++
			case ' ':
				curHunk.Lines = append(curHunk.Lines, model.DiffLine{
					Kind: model.LineContext, Text: raw[1:], OldLineNumber: oldLine, NewLineNumber: newLine,
				})
				oldLine++
				newLine++
			}
		}
	}
	flush()

	// Resolve name/type.
	if meta.Name == "" {
		meta.Name = firstNonEmpty(gitNew, gitOld, resolvePathFromMarkers(minusPath, plusPath))
	}
	if meta.PrevName == "" && gitOld != "" && gitOld != meta.Name {
		meta.PrevName = gitOld
	}
	switch {
	case sawNewFile || minusPath == "/dev/null":
		meta.Type = model.ChangeNew
	case sawDeleted || plusPath == "/dev/null":
		meta.Type = model.ChangeDeleted
	case sawRename && len(meta.Hunks) == 0:
		meta.Type = model.ChangeRename
	default:
		meta.Type = model.ChangeChange
	}

	computeLineCounts(&meta)
	pf.Metadata = meta
	return pf
}

// hunkSpec returns just the "@@ ... @@" portion of a hunk header line.
func hunkSpec(line string) string {
	rest := line[2:]
	end := strings.Index(rest, "@@")
	if end == -1 {
		return line
	}
	return "@@" + rest[:end+2]
}

// parseGitHeaderPaths extracts a/old and b/new from a "diff --git a/x b/y" line.
func parseGitHeaderPaths(line string) (oldPath, newPath string) {
	body := strings.TrimPrefix(line, "diff --git ")
	// Common case: "a/<path> b/<path>" with no spaces in the path.
	fields := strings.Fields(body)
	if len(fields) == 2 {
		return stripDiffPathPrefix(fields[0]), stripDiffPathPrefix(fields[1])
	}
	// Fallback for paths containing spaces: split on " b/".
	if idx := strings.Index(body, " b/"); idx != -1 {
		return stripDiffPathPrefix(body[:idx]), stripDiffPathPrefix(body[idx+1:])
	}
	return "", ""
}

// stripDiffPathPrefix removes a/ b/ prefixes and timestamp suffixes.
func stripDiffPathPrefix(p string) string {
	p = strings.TrimSpace(p)
	if tab := strings.IndexByte(p, '\t'); tab != -1 {
		p = p[:tab]
	}
	if p == "/dev/null" {
		return p
	}
	for _, prefix := range []string{"a/", "b/", "i/", "w/", "c/", "o/"} {
		if strings.HasPrefix(p, prefix) {
			return p[len(prefix):]
		}
	}
	return p
}

func resolvePathFromMarkers(minus, plus string) string {
	if plus != "" && plus != "/dev/null" {
		return plus
	}
	if minus != "" && minus != "/dev/null" {
		return minus
	}
	return plus
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" && v != "/dev/null" {
			return v
		}
	}
	return ""
}

// computeLineCounts fills SplitLineCount/UnifiedLineCount and per-hunk stats.
func computeLineCounts(meta *model.FileDiffMetadata) {
	split, unified := 0, 0
	for _, h := range meta.Hunks {
		adds, dels, ctx := 0, 0, 0
		for _, l := range h.Lines {
			switch l.Kind {
			case model.LineAddition:
				adds++
			case model.LineDeletion:
				dels++
			case model.LineContext:
				ctx++
			}
		}
		unified += adds + dels + ctx
		// Split view pads the shorter change side: max(adds,dels) + context.
		if adds > dels {
			split += adds + ctx
		} else {
			split += dels + ctx
		}
	}
	meta.UnifiedLineCount = unified
	meta.SplitLineCount = split
}

// Stats sums additions and deletions across all hunks of a metadata.
func Stats(meta model.FileDiffMetadata) model.Stats {
	var s model.Stats
	for _, h := range meta.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case model.LineAddition:
				s.Additions++
			case model.LineDeletion:
				s.Deletions++
			}
		}
	}
	return s
}
