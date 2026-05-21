// Package model defines the shared data model that every input source
// (git, jj, file pairs, patches) normalizes into before review or rendering.
package model

// LayoutMode controls how diffs are arranged on screen.
type LayoutMode string

const (
	LayoutAuto  LayoutMode = "auto"
	LayoutSplit LayoutMode = "split"
	LayoutStack LayoutMode = "stack"
)

// VcsMode selects the version-control backend.
type VcsMode string

const (
	VcsGit VcsMode = "git"
	VcsJJ  VcsMode = "jj"
)

// TerminalThemeMode is the detected light/dark preference of the terminal.
type TerminalThemeMode string

const (
	ThemeModeLight TerminalThemeMode = "light"
	ThemeModeDark  TerminalThemeMode = "dark"
)

// ReviewNoteSource identifies who authored a review note.
type ReviewNoteSource string

const (
	NoteSourceAI    ReviewNoteSource = "ai"
	NoteSourceAgent ReviewNoteSource = "agent"
	NoteSourceUser  ReviewNoteSource = "user"
)

// ChangeType mirrors Pierre's FileDiffMetadata.type.
type ChangeType string

const (
	ChangeChange  ChangeType = "change"
	ChangeNew     ChangeType = "new"
	ChangeDeleted ChangeType = "deleted"
	ChangeRename  ChangeType = "rename-pure"
)

// LineKind classifies a single diff line.
type LineKind string

const (
	LineContext  LineKind = "context"
	LineAddition LineKind = "addition"
	LineDeletion LineKind = "deletion"
)

// AgentAnnotation is one hunk/line-scoped rationale entry from a sidecar.
type AgentAnnotation struct {
	ID         string   `json:"id,omitempty"`
	OldRange   *[2]int  `json:"oldRange,omitempty"`
	NewRange   *[2]int  `json:"newRange,omitempty"`
	Summary    string   `json:"summary"`
	Rationale  string   `json:"rationale,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Confidence string   `json:"confidence,omitempty"`
	Source     string   `json:"source,omitempty"`
	Title      string   `json:"title,omitempty"`
	Author     string   `json:"author,omitempty"`
	CreatedAt  string   `json:"createdAt,omitempty"`
	UpdatedAt  string   `json:"updatedAt,omitempty"`
	Editable   bool     `json:"editable,omitempty"`
}

// AgentFileContext groups annotations for one file.
type AgentFileContext struct {
	Path        string            `json:"path"`
	Summary     string            `json:"summary,omitempty"`
	Annotations []AgentAnnotation `json:"annotations"`
}

// AgentContext is the parsed --agent-context sidecar.
type AgentContext struct {
	Version int                `json:"version"`
	Summary string             `json:"summary,omitempty"`
	Files   []AgentFileContext `json:"files"`
}

// Stats holds per-file addition/deletion counts.
type Stats struct {
	Additions int
	Deletions int
}

// DiffFile is one reviewable file within a changeset.
type DiffFile struct {
	ID             string
	Path           string
	PreviousPath   string
	Patch          string
	Language       string
	Stats          Stats
	Metadata       FileDiffMetadata
	Agent          *AgentFileContext
	IsUntracked    bool
	IsBinary       bool
	IsTooLarge     bool
	StatsTruncated bool
}

// Changeset is the fully normalized review payload.
type Changeset struct {
	ID           string
	SourceLabel  string
	Title        string
	Summary      string
	AgentSummary string
	Files        []DiffFile
}

// FileDiffMetadata is the parsed unified-diff structure for one file.
// It replaces @pierre/diffs' FileDiffMetadata.
type FileDiffMetadata struct {
	Name      string
	PrevName  string
	Type      ChangeType
	Hunks     []Hunk
	IsPartial bool

	// SplitLineCount/UnifiedLineCount are precomputed render heights.
	SplitLineCount   int
	UnifiedLineCount int
}

// Hunk is one @@ ... @@ region.
type Hunk struct {
	DeletionStart   int
	DeletionCount   int
	AdditionStart   int
	AdditionCount   int
	HunkSpecs       string // raw "@@ -a,b +c,d @@" header
	HunkContext     string // text after the second @@
	Lines           []DiffLine
	CollapsedBefore int // count of unchanged lines collapsed before this hunk
}

// DiffLine is one physical line within a hunk.
type DiffLine struct {
	Kind          LineKind
	Text          string
	OldLineNumber int // 0 when not applicable
	NewLineNumber int // 0 when not applicable
}

// CommonOptions are the view flags shared by every input mode.
type CommonOptions struct {
	Mode             LayoutMode
	Vcs              VcsMode
	Theme            string
	AgentContext     string
	Pager            bool
	Watch            bool
	ExcludeUntracked *bool
	LineNumbers      *bool
	WrapLines        *bool
	HunkHeaders      *bool
	AgentNotes       *bool
	CopyDecorations  *bool
}

// PersistedViewPreferences are the resolved, non-pointer view settings.
type PersistedViewPreferences struct {
	Mode            LayoutMode
	Theme           string
	ShowLineNumbers bool
	WrapLines       bool
	ShowHunkHeaders bool
	ShowAgentNotes  bool
	CopyDecorations bool
}

// AppBootstrap is the fully loaded state handed to the TUI.
type AppBootstrap struct {
	Input                  CliInput
	Changeset              Changeset
	InitialMode            LayoutMode
	InitialTheme           string
	InitialThemeMode       TerminalThemeMode
	InitialShowLineNumbers bool
	InitialWrapLines       bool
	InitialShowHunkHeaders bool
	InitialShowAgentNotes  bool
	InitialCopyDecorations bool
}
