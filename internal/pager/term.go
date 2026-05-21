package pager

import (
	"os"

	"github.com/charmbracelet/x/term"
)

// termSize returns the stdout terminal dimensions.
func termSize() (int, int, error) {
	return term.GetSize(os.Stdout.Fd())
}
