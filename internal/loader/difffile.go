package loader

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/digni/ghunk/internal/diffparse"
	"github.com/digni/ghunk/internal/model"
)

// buildOpts carries optional overrides when assembling a DiffFile.
type buildOpts struct {
	previousPath   string
	isUntracked    bool
	isBinary       bool
	isTooLarge     bool
	statsTruncated bool
	stats          *model.Stats
}

// buildDiffFile assembles one reviewable DiffFile from parsed metadata.
func buildDiffFile(meta model.FileDiffMetadata, patch string, index int, sourcePrefix string, agent *model.AgentContext, opts buildOpts) model.DiffFile {
	path := meta.Name
	previousPath := opts.previousPath
	if previousPath == "" {
		previousPath = meta.PrevName
	}

	stats := diffparse.Stats(meta)
	if opts.stats != nil {
		stats = *opts.stats
	}

	return model.DiffFile{
		ID:             fmt.Sprintf("%s:%d:%s", sourcePrefix, index, path),
		Path:           path,
		PreviousPath:   previousPath,
		Patch:          patch,
		Language:       languageForPath(path),
		Stats:          stats,
		Metadata:       meta,
		Agent:          findAgentFileContext(agent, path, previousPath),
		IsUntracked:    opts.isUntracked,
		IsBinary:       opts.isBinary,
		IsTooLarge:     opts.isTooLarge,
		StatsTruncated: opts.statsTruncated,
	}
}

// languageForPath maps a file extension to a chroma lexer name hint.
func languageForPath(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	case ".c", ".h":
		return "c"
	case ".cpp", ".cc", ".hpp":
		return "cpp"
	case ".java":
		return "java"
	case ".rb":
		return "ruby"
	case ".sh", ".bash":
		return "bash"
	case ".json":
		return "json"
	case ".toml":
		return "toml"
	case ".yaml", ".yml":
		return "yaml"
	case ".md":
		return "markdown"
	case ".html":
		return "html"
	case ".css":
		return "css"
	}
	return ""
}

func basename(path string) string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}
