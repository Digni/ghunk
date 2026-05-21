// Package diffparse parses unified diff text into the model's FileDiffMetadata,
// generates diffs between two files, and splits multi-file patches. It replaces
// the @pierre/diffs dependency used by the original TypeScript project.
package diffparse

import "strings"

// Normalize standardizes line endings and guarantees a trailing newline so the
// line-oriented parser sees consistent input.
func Normalize(patch string) string {
	if patch == "" {
		return ""
	}
	s := strings.ReplaceAll(patch, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s
}
