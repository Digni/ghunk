package diffparse

import "strings"

// SplitIntoFileChunks divides a multi-file unified diff into one string per
// file. It recognizes both git-style ("diff --git") and plain unified
// ("--- "/"+++ ") file boundaries.
func SplitIntoFileChunks(patch string) []string {
	if strings.TrimSpace(patch) == "" {
		return nil
	}
	lines := strings.Split(patch, "\n")

	var chunks []string
	var cur []string
	inFile := false

	flush := func() {
		if len(cur) > 0 {
			chunks = append(chunks, strings.Join(cur, "\n"))
			cur = nil
		}
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		isGitBoundary := strings.HasPrefix(line, "diff --git ")
		// A plain "--- " boundary only when not already inside git headers and
		// the next line starts with "+++ ".
		isPlainBoundary := !isGitBoundary && strings.HasPrefix(line, "--- ") &&
			i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ ") &&
			!precededByGitHeader(lines, i)

		if isGitBoundary || isPlainBoundary {
			if inFile {
				flush()
			}
			inFile = true
		}
		if inFile {
			cur = append(cur, line)
		}
	}
	flush()
	return chunks
}

// precededByGitHeader reports whether the "--- " at index i belongs to a
// git-style header block already opened by a "diff --git" line.
func precededByGitHeader(lines []string, i int) bool {
	for j := i - 1; j >= 0; j-- {
		l := lines[j]
		if strings.HasPrefix(l, "diff --git ") {
			return true
		}
		if strings.HasPrefix(l, "@@") || strings.HasPrefix(l, "--- ") {
			return false
		}
	}
	return false
}
