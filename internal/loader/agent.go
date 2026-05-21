package loader

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/digni/ghunk/internal/model"
)

// LoadAgentContext reads and validates an --agent-context sidecar. An empty
// path returns nil; "-" reads stdin.
func LoadAgentContext(path, cwd string) (*model.AgentContext, error) {
	if path == "" {
		return nil, nil
	}
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(filepath.Join(cwd, path))
	}
	if err != nil {
		return nil, err
	}
	var ctx model.AgentContext
	if err := json.Unmarshal(data, &ctx); err != nil {
		return nil, err
	}
	return &ctx, nil
}

// findAgentFileContext matches a diff file to its sidecar entry by current or
// previous path.
func findAgentFileContext(ctx *model.AgentContext, path, previousPath string) *model.AgentFileContext {
	if ctx == nil {
		return nil
	}
	for i := range ctx.Files {
		if ctx.Files[i].Path == path || (previousPath != "" && ctx.Files[i].Path == previousPath) {
			return &ctx.Files[i]
		}
	}
	return nil
}
