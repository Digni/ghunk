package loader

import (
	"os"

	"github.com/digni/ghunk/internal/model"
)

// isProbablyBinaryFile sniffs the first chunk of a file for NUL bytes.
func isProbablyBinaryFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 8000)
	n, _ := f.Read(buf)
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return true
		}
	}
	return false
}

// skippedBinaryMetadata builds placeholder metadata for a skipped binary file.
func skippedBinaryMetadata(path string, changeType model.ChangeType) model.FileDiffMetadata {
	return model.FileDiffMetadata{Name: path, Type: changeType, IsPartial: true}
}

// skippedLargeMetadata builds placeholder metadata for a skipped large file.
func skippedLargeMetadata(path string, changeType model.ChangeType) model.FileDiffMetadata {
	return model.FileDiffMetadata{Name: path, Type: changeType, IsPartial: true}
}
