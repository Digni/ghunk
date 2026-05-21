package model

// CliInput is one normalized review request. Concrete kinds implement it.
type CliInput interface {
	isCliInput()
	Opts() CommonOptions
}

// VcsCommandInput is `hunk diff [target]` against a working tree or range.
type VcsCommandInput struct {
	Range     string
	Staged    bool
	Pathspecs []string
	Options   CommonOptions
}

func (VcsCommandInput) isCliInput()           {}
func (i VcsCommandInput) Opts() CommonOptions { return i.Options }

// ShowCommandInput is `hunk show [ref]`.
type ShowCommandInput struct {
	Ref       string
	Pathspecs []string
	Options   CommonOptions
}

func (ShowCommandInput) isCliInput()           {}
func (i ShowCommandInput) Opts() CommonOptions { return i.Options }

// StashShowCommandInput is `hunk stash show [ref]` (git only).
type StashShowCommandInput struct {
	Ref     string
	Options CommonOptions
}

func (StashShowCommandInput) isCliInput()           {}
func (i StashShowCommandInput) Opts() CommonOptions { return i.Options }

// FileCommandInput is `hunk diff <left> <right>`.
type FileCommandInput struct {
	Left    string
	Right   string
	Options CommonOptions
}

func (FileCommandInput) isCliInput()           {}
func (i FileCommandInput) Opts() CommonOptions { return i.Options }

// PatchCommandInput is `hunk patch [file]` or stdin.
type PatchCommandInput struct {
	File    string
	Text    string
	Options CommonOptions
}

func (PatchCommandInput) isCliInput()           {}
func (i PatchCommandInput) Opts() CommonOptions { return i.Options }

// DiffToolCommandInput is `hunk difftool <left> <right> [path]`.
type DiffToolCommandInput struct {
	Left    string
	Right   string
	Path    string
	Options CommonOptions
}

func (DiffToolCommandInput) isCliInput()           {}
func (i DiffToolCommandInput) Opts() CommonOptions { return i.Options }
