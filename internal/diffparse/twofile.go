package diffparse

import (
	udiff "github.com/aymanbagabas/go-udiff"
)

// TwoFileUnified produces a unified diff between two file contents using a
// Myers diff with the given amount of surrounding context.
func TwoFileUnified(displayPath, oldText, newText string) string {
	// go-udiff emits standard unified output with --- /+++ headers.
	return udiff.Unified(displayPath, displayPath, oldText, newText)
}
