// Package wire defines the JSON envelopes exchanged between Hunk TUI sessions,
// the local broker daemon, and agent clients. Field names match the original
// TypeScript protocol so a mixed fleet stays compatible.
package wire

import "encoding/json"

// Client -> Broker message types.
const (
	MsgRegister      = "register"
	MsgSnapshot      = "snapshot"
	MsgHeartbeat     = "heartbeat"
	MsgCommandResult = "command-result"
)

// Broker -> Client message type.
const MsgCommand = "command"

// Command names dispatched to a session.
const (
	CmdComment        = "comment"
	CmdCommentBatch   = "comment_batch"
	CmdNavigateToHunk = "navigate_to_hunk"
	CmdReloadSession  = "reload_session"
	CmdRemoveComment  = "remove_comment"
	CmdClearComments  = "clear_comments"
)

// ClientMessage is any message sent from a session to the broker.
type ClientMessage struct {
	Type         string          `json:"type"`
	SessionID    string          `json:"sessionId,omitempty"`
	Registration *Registration   `json:"registration,omitempty"`
	Snapshot     *Snapshot       `json:"snapshot,omitempty"`
	RequestID    string          `json:"requestId,omitempty"`
	OK           *bool           `json:"ok,omitempty"`
	Result       json.RawMessage `json:"result,omitempty"`
	Error        string          `json:"error,omitempty"`
}

// ServerMessage is any message sent from the broker to a session.
type ServerMessage struct {
	Type      string          `json:"type"`
	RequestID string          `json:"requestId,omitempty"`
	Command   string          `json:"command,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
}

// Registration announces a session and its file list.
type Registration struct {
	RegistrationVersion int           `json:"registrationVersion"`
	SessionID           string        `json:"sessionId"`
	PID                 int           `json:"pid"`
	Cwd                 string        `json:"cwd"`
	RepoRoot            string        `json:"repoRoot"`
	LaunchedAt          string        `json:"launchedAt"`
	Terminal            *TerminalInfo `json:"terminal,omitempty"`
	Info                SessionInfo   `json:"info"`
}

// TerminalInfo describes the hosting terminal.
type TerminalInfo struct {
	Program   string             `json:"program,omitempty"`
	Locations []TerminalLocation `json:"locations,omitempty"`
}

// TerminalLocation pinpoints a session within a terminal multiplexer.
type TerminalLocation struct {
	Source   string `json:"source,omitempty"`
	TTY      string `json:"tty,omitempty"`
	WindowID string `json:"windowId,omitempty"`
	TabID    string `json:"tabId,omitempty"`
	PaneID   string `json:"paneId,omitempty"`
}

// SessionInfo is the changeset overview carried in a registration.
type SessionInfo struct {
	InputKind   string        `json:"inputKind"`
	Title       string        `json:"title"`
	SourceLabel string        `json:"sourceLabel"`
	Files       []SessionFile `json:"files"`
}

// SessionFile summarizes one reviewable file.
type SessionFile struct {
	ID           string        `json:"id"`
	Path         string        `json:"path"`
	PreviousPath string        `json:"previousPath,omitempty"`
	Additions    int           `json:"additions"`
	Deletions    int           `json:"deletions"`
	HunkCount    int           `json:"hunkCount"`
	Patch        string        `json:"patch,omitempty"`
	Hunks        []SessionHunk `json:"hunks,omitempty"`
}

// SessionHunk summarizes one hunk for navigation.
type SessionHunk struct {
	Index    int    `json:"index"`
	Header   string `json:"header"`
	OldRange [2]int `json:"oldRange"`
	NewRange [2]int `json:"newRange"`
}

// Snapshot is the live UI state of a session.
type Snapshot struct {
	UpdatedAt string       `json:"updatedAt"`
	State     SessionState `json:"state"`
}

// SessionState mirrors the TUI selection and live comments.
type SessionState struct {
	SelectedFileID       string        `json:"selectedFileId,omitempty"`
	SelectedFilePath     string        `json:"selectedFilePath,omitempty"`
	SelectedHunkIndex    int           `json:"selectedHunkIndex"`
	SelectedHunkOldRange [2]int        `json:"selectedHunkOldRange"`
	SelectedHunkNewRange [2]int        `json:"selectedHunkNewRange"`
	ShowAgentNotes       bool          `json:"showAgentNotes"`
	LiveCommentCount     int           `json:"liveCommentCount"`
	LiveComments         []LiveComment `json:"liveComments"`
	ReviewNoteCount      int           `json:"reviewNoteCount"`
	ReviewNotes          []ReviewNote  `json:"reviewNotes"`
}

// LiveComment is one inline review note attached during a session.
type LiveComment struct {
	CommentID string `json:"commentId"`
	FilePath  string `json:"filePath"`
	HunkIndex int    `json:"hunkIndex"`
	Side      string `json:"side"`
	Line      int    `json:"line"`
	Summary   string `json:"summary"`
	Rationale string `json:"rationale,omitempty"`
	Author    string `json:"author,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// ReviewNote is a sidecar-derived note surfaced in review output.
type ReviewNote struct {
	NoteID    string `json:"noteId"`
	Source    string `json:"source"`
	FilePath  string `json:"filePath"`
	HunkIndex int    `json:"hunkIndex"`
	OldRange  [2]int `json:"oldRange"`
	NewRange  [2]int `json:"newRange"`
	Body      string `json:"body"`
	Title     string `json:"title,omitempty"`
	Author    string `json:"author,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Editable  bool   `json:"editable"`
}

// --- Command input payloads (broker -> session) ---

// CommentInput drives the `comment` and `remove_comment` commands.
type CommentInput struct {
	FilePath  string `json:"filePath"`
	Side      string `json:"side,omitempty"`
	Line      int    `json:"line,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Rationale string `json:"rationale,omitempty"`
	Author    string `json:"author,omitempty"`
	Reveal    bool   `json:"reveal,omitempty"`
	CommentID string `json:"commentId,omitempty"`
}

// CommentBatchInput drives `comment_batch`.
type CommentBatchInput struct {
	Comments   []BatchComment `json:"comments"`
	RevealMode string         `json:"revealMode,omitempty"`
}

// BatchComment is one entry of a comment batch.
type BatchComment struct {
	FilePath   string `json:"filePath"`
	HunkNumber int    `json:"hunkNumber,omitempty"`
	Side       string `json:"side,omitempty"`
	Line       int    `json:"line,omitempty"`
	Summary    string `json:"summary"`
	Rationale  string `json:"rationale,omitempty"`
	Author     string `json:"author,omitempty"`
}

// NavigateInput drives `navigate_to_hunk`.
type NavigateInput struct {
	FilePath         string `json:"filePath,omitempty"`
	HunkNumber       int    `json:"hunkNumber,omitempty"`
	Side             string `json:"side,omitempty"`
	Line             int    `json:"line,omitempty"`
	CommentDirection string `json:"commentDirection,omitempty"`
}

// ClearInput drives `clear_comments`.
type ClearInput struct {
	FilePath string `json:"filePath,omitempty"`
}

// --- HTTP /broker request/response ---

// BrokerRequest is the JSON body posted to POST /broker by agent clients.
type BrokerRequest struct {
	Action   string          `json:"action"`
	Selector *Selector       `json:"selector,omitempty"`
	Params   json.RawMessage `json:"params,omitempty"`
}

// Selector targets a live session.
type Selector struct {
	SessionID   string `json:"sessionId,omitempty"`
	SessionPath string `json:"sessionPath,omitempty"`
	RepoRoot    string `json:"repoRoot,omitempty"`
}

// ListedSession is the summary returned by `list`/`get`.
type ListedSession struct {
	SessionID   string `json:"sessionId"`
	PID         int    `json:"pid"`
	Cwd         string `json:"cwd"`
	RepoRoot    string `json:"repoRoot"`
	Title       string `json:"title"`
	SourceLabel string `json:"sourceLabel"`
	InputKind   string `json:"inputKind"`
	FileCount   int    `json:"fileCount"`
	LaunchedAt  string `json:"launchedAt"`
	UpdatedAt   string `json:"updatedAt"`
}
