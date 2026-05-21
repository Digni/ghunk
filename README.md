# ghunk

A Go port of [modem-dev/hunk](https://github.com/modem-dev/hunk) — a review-first
terminal diff viewer for agent-authored changesets.

The original is written in TypeScript on Bun, built on the
[OpenTUI](https://github.com/anomalyco/opentui) React terminal framework and the
[`@pierre/diffs`](https://www.npmjs.com/package/@pierre/diffs) engine. This port
re-implements the same behavior with idiomatic Go and widely-used libraries:

| Concern             | Original (TS)        | This port (Go)                          |
| ------------------- | -------------------- | --------------------------------------- |
| CLI                 | commander            | `spf13/cobra`                           |
| Interactive TUI     | OpenTUI (React)      | `charmbracelet/bubbletea` + `lipgloss`  |
| Diff parsing/engine | `@pierre/diffs`      | hand-written parser in `internal/diffparse` |
| Two-file diffing    | `diff` (npm)         | `aymanbagabas/go-udiff`                 |
| Syntax highlighting | Pierre/Shiki         | `alecthomas/chroma`                     |
| Config              | TOML                 | `BurntSushi/toml`                       |
| Session broker      | Bun/Node websocket   | `gorilla/websocket` + `net/http`        |
| Watch mode          | Bun fs watch         | `fsnotify/fsnotify`                     |

## Install / build

```bash
go build -o hunk ./cmd/hunk
```

## Usage

```bash
hunk                              # show help
hunk --version                    # print version
hunk diff                         # review working-tree changes (incl. untracked)
hunk diff --staged                # review staged changes
hunk diff main...feature          # review a range
hunk diff before.go after.go      # compare two files
hunk show [ref]                   # review a commit (defaults to HEAD)
hunk stash show [ref]             # review a stash entry (git only)
hunk patch [file]                 # review a patch file, or stdin with `-`
git diff | hunk patch -           # review a patch from stdin
hunk pager                        # git core.pager wrapper with diff detection
hunk difftool <left> <right> [p]  # git difftool file pairs
hunk skill path                   # print the bundled review-skill path
hunk daemon serve                 # run the local session broker daemon
hunk session <subcommand>         # drive a live session (for agents)
```

When stdout is a TTY, review commands open the interactive viewer. When piped or
when `--pager` is used, they render a static colored diff.

### Interactive keys

`↑/↓` `j/k` scroll · `PgUp/PgDn` `b/f/space` page · `g/G` top/bottom ·
`[`/`]` previous/next hunk · `n/p` previous/next file · `s` cycle layout ·
`l` toggle line numbers · `w` toggle wrap · `a` toggle agent notes ·
`t` cycle theme · `q` quit.

### Config

Layered TOML, low to high precedence: built-in defaults → user config
(`~/.config/hunk/config.toml` or `$XDG_CONFIG_HOME/hunk/config.toml`) → repo
config (`.hunk/config.toml`) → per-command `[diff]`/`[show]`/… section →
`[pager]` section (pager mode only) → CLI flags.

```toml
theme = "graphite"        # graphite, midnight, paper, ember
mode = "auto"             # auto, split, stack
vcs = "git"               # git, jj
watch = false
exclude_untracked = false
line_numbers = true
wrap_lines = false
agent_notes = false
```

### Session daemon (agent control)

`hunk daemon serve` runs a loopback websocket + HTTP broker (default
`127.0.0.1:47657`, override with `HUNK_MCP_HOST`/`HUNK_MCP_PORT`). Interactive
sessions auto-register with it, and agents drive them via `hunk session list /
get / context / review / navigate / comment …`, which talk to the daemon over
HTTP. The wire protocol field names match the original so a mixed fleet stays
compatible.

## Architecture

```
cmd/hunk                  # composition root: wires CLI -> subsystems
internal/
  model       # shared Changeset / DiffFile / CliInput model
  cli         # cobra command tree, argument normalization
  config      # layered TOML resolution
  diffparse   # unified-diff parser + two-file diff (replaces @pierre/diffs)
  vcs         # git + jujutsu adapters (shell out)
  loader      # CliInput -> AppBootstrap (changeset assembly, agent sidecar)
  render      # themed split/stack row rendering + chroma highlighting
  theme       # graphite / midnight / paper / ember palettes
  pager       # stdin diff detection, passthrough, static render, text fallback
  tui         # bubbletea interactive viewer
  wire        # JSON envelopes shared by broker/session/tui
  broker      # session daemon: websocket /session + HTTP control API
  session     # `hunk session` CLI side + TUI-side broker bridge
  paths, version
```

## Status

Implemented and tested end to end: CLI surface; git/jj loaders; unified-diff
parsing; two-file, patch, stdin, working-tree, commit, and stash sources; config
layering; static colored rendering (split + stack); the interactive viewer; the
websocket daemon + session control protocol (verified with a full round-trip
test).

Not yet ported (clearly-marked follow-ups): line-level word-diff emphasis,
`--watch` auto-reload wiring, `session reload` re-execution inside a live
session, terminal light/dark auto-detection, and row virtualization tuning for
very large changesets.
