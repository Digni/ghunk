// Package session implements the `ghunk session ...` agent-control commands
// (CLI side) and the TUI-side broker bridge that registers a live session and
// responds to dispatched commands.
package session

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/digni/ghunk/internal/broker"
	"github.com/digni/ghunk/internal/wire"
)

// Run parses session subcommand tokens and executes them against the daemon.
func Run(tokens []string) error {
	if len(tokens) == 0 || tokens[0] == "--help" || tokens[0] == "-h" {
		fmt.Fprint(os.Stdout, helpText())
		return nil
	}
	sub := tokens[0]
	rest := tokens[1:]

	switch sub {
	case "list":
		return runList(rest)
	case "get", "context":
		return runSelectorAction(sub, rest)
	case "review":
		return runReview(rest)
	case "navigate":
		return runNavigate(rest)
	case "reload":
		return runReload(rest)
	case "comment":
		return runComment(rest)
	}
	return fmt.Errorf("unknown session command: %s", sub)
}

// flags is a tiny parser for the session subcommands' option style.
type flags struct {
	positional []string
	str        map[string]string
	bools      map[string]bool
}

func parseFlags(tokens []string) flags {
	f := flags{str: map[string]string{}, bools: map[string]bool{}}
	boolFlags := map[string]bool{
		"--json": true, "--include-patch": true, "--include-notes": true,
		"--next-comment": true, "--prev-comment": true, "--focus": true,
		"--stdin": true, "--yes": true,
	}
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if strings.HasPrefix(t, "--") {
			if boolFlags[t] {
				f.bools[t] = true
				continue
			}
			if i+1 < len(tokens) {
				f.str[t] = tokens[i+1]
				i++
			}
			continue
		}
		f.positional = append(f.positional, t)
	}
	return f
}

func (f flags) selector() (*wire.Selector, error) {
	repo := f.str["--repo"]
	var id string
	if len(f.positional) > 0 {
		id = f.positional[0]
	}
	if id != "" && repo != "" {
		return nil, fmt.Errorf("specify either <session-id> or --repo <path>, not both")
	}
	if id == "" && repo == "" {
		return nil, fmt.Errorf("specify one live Hunk session with <session-id> or --repo <path>")
	}
	if id != "" {
		return &wire.Selector{SessionID: id}, nil
	}
	abs, _ := os.Getwd()
	if repo != "" {
		abs = repo
	}
	return &wire.Selector{RepoRoot: abs}, nil
}

func client() (*broker.Client, error) {
	c := broker.NewClient()
	if err := c.EnsureDaemon(); err != nil {
		return nil, err
	}
	return c, nil
}

func emit(raw json.RawMessage, jsonOut bool) error {
	if jsonOut {
		fmt.Fprintln(os.Stdout, string(raw))
		return nil
	}
	// Pretty-print for human consumption.
	var pretty any
	if err := json.Unmarshal(raw, &pretty); err == nil {
		b, _ := json.MarshalIndent(pretty, "", "  ")
		fmt.Fprintln(os.Stdout, string(b))
		return nil
	}
	fmt.Fprintln(os.Stdout, string(raw))
	return nil
}

func runList(tokens []string) error {
	f := parseFlags(tokens)
	c, err := client()
	if err != nil {
		return err
	}
	raw, err := c.Do(wire.BrokerRequest{Action: "list"})
	if err != nil {
		return err
	}
	return emit(raw, f.bools["--json"])
}

func runSelectorAction(action string, tokens []string) error {
	f := parseFlags(tokens)
	sel, err := f.selector()
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}
	raw, err := c.Do(wire.BrokerRequest{Action: action, Selector: sel})
	if err != nil {
		return err
	}
	return emit(raw, f.bools["--json"])
}

func runReview(tokens []string) error {
	f := parseFlags(tokens)
	sel, err := f.selector()
	if err != nil {
		return err
	}
	params, _ := json.Marshal(map[string]bool{
		"includePatch": f.bools["--include-patch"],
		"includeNotes": f.bools["--include-notes"],
	})
	c, err := client()
	if err != nil {
		return err
	}
	raw, err := c.Do(wire.BrokerRequest{Action: "review", Selector: sel, Params: params})
	if err != nil {
		return err
	}
	return emit(raw, f.bools["--json"])
}

func runNavigate(tokens []string) error {
	f := parseFlags(tokens)
	sel, err := f.selector()
	if err != nil {
		return err
	}
	in := wire.NavigateInput{FilePath: f.str["--file"]}
	if f.bools["--next-comment"] {
		in.CommentDirection = "next"
	} else if f.bools["--prev-comment"] {
		in.CommentDirection = "prev"
	}
	if v, ok := f.str["--hunk"]; ok {
		in.HunkNumber = atoi(v)
	}
	if v, ok := f.str["--old-line"]; ok {
		in.Side, in.Line = "old", atoi(v)
	}
	if v, ok := f.str["--new-line"]; ok {
		in.Side, in.Line = "new", atoi(v)
	}
	params, _ := json.Marshal(in)
	c, err := client()
	if err != nil {
		return err
	}
	raw, err := c.Do(wire.BrokerRequest{Action: "navigate", Selector: sel, Params: params})
	if err != nil {
		return err
	}
	return emit(raw, f.bools["--json"])
}

func runReload(tokens []string) error {
	// Reload forwards the replacement command tokens after `--` to the session.
	sep := indexOf(tokens, "--")
	outer := tokens
	var nested []string
	if sep >= 0 {
		outer = tokens[:sep]
		nested = tokens[sep+1:]
	}
	f := parseFlags(outer)
	sel, err := f.selector()
	if err != nil {
		return err
	}
	if len(nested) == 0 {
		return fmt.Errorf("pass the replacement command after `--`, e.g. `ghunk session reload --repo . -- diff`")
	}
	params, _ := json.Marshal(map[string]any{
		"tokens": nested,
		"source": f.str["--source"],
	})
	c, err := client()
	if err != nil {
		return err
	}
	raw, err := c.Do(wire.BrokerRequest{Action: "reload", Selector: sel, Params: params})
	if err != nil {
		return err
	}
	return emit(raw, f.bools["--json"])
}

func runComment(tokens []string) error {
	if len(tokens) == 0 {
		fmt.Fprint(os.Stdout, commentHelp())
		return nil
	}
	sub := tokens[0]
	rest := tokens[1:]
	f := parseFlags(rest)
	sel, err := f.selector()
	if err != nil {
		return err
	}
	c, err := client()
	if err != nil {
		return err
	}

	switch sub {
	case "add":
		in := wire.CommentInput{
			FilePath:  f.str["--file"],
			Summary:   f.str["--summary"],
			Rationale: f.str["--rationale"],
			Author:    f.str["--author"],
			Reveal:    f.bools["--focus"],
		}
		if v, ok := f.str["--old-line"]; ok {
			in.Side, in.Line = "old", atoi(v)
		}
		if v, ok := f.str["--new-line"]; ok {
			in.Side, in.Line = "new", atoi(v)
		}
		params, _ := json.Marshal(in)
		raw, err := c.Do(wire.BrokerRequest{Action: "comment-add", Selector: sel, Params: params})
		if err != nil {
			return err
		}
		return emit(raw, f.bools["--json"])
	case "apply":
		if !f.bools["--stdin"] {
			return fmt.Errorf("pass --stdin to read batch comments from stdin JSON")
		}
		data, _ := io.ReadAll(os.Stdin)
		var payload wire.CommentBatchInput
		if err := json.Unmarshal(data, &payload); err != nil {
			return fmt.Errorf("session comment apply expected valid JSON on stdin")
		}
		if f.bools["--focus"] {
			payload.RevealMode = "first"
		}
		params, _ := json.Marshal(payload)
		raw, err := c.Do(wire.BrokerRequest{Action: "comment-apply", Selector: sel, Params: params})
		if err != nil {
			return err
		}
		return emit(raw, f.bools["--json"])
	case "list":
		params, _ := json.Marshal(map[string]string{"filePath": f.str["--file"], "type": f.str["--type"]})
		raw, err := c.Do(wire.BrokerRequest{Action: "comment-list", Selector: sel, Params: params})
		if err != nil {
			return err
		}
		return emit(raw, f.bools["--json"])
	case "rm":
		id := ""
		if len(f.positional) > 1 {
			id = f.positional[1]
		}
		params, _ := json.Marshal(wire.CommentInput{CommentID: id})
		raw, err := c.Do(wire.BrokerRequest{Action: "comment-rm", Selector: sel, Params: params})
		if err != nil {
			return err
		}
		return emit(raw, f.bools["--json"])
	case "clear":
		if !f.bools["--yes"] {
			return fmt.Errorf("pass --yes to clear live comments")
		}
		params, _ := json.Marshal(wire.ClearInput{FilePath: f.str["--file"]})
		raw, err := c.Do(wire.BrokerRequest{Action: "comment-clear", Selector: sel, Params: params})
		if err != nil {
			return err
		}
		return emit(raw, f.bools["--json"])
	}
	return fmt.Errorf("supported comment subcommands are add, apply, list, rm, and clear")
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

func helpText() string {
	return strings.Join([]string{
		"Usage: ghunk session <subcommand> [options]",
		"",
		"  ghunk session list [--json]",
		"  ghunk session get (<session-id> | --repo <path>) [--json]",
		"  ghunk session context (<session-id> | --repo <path>) [--json]",
		"  ghunk session review (<session-id> | --repo <path>) [--include-patch] [--include-notes]",
		"  ghunk session navigate (<session-id> | --repo <path>) --file <path> (--hunk <n> | --old-line <n> | --new-line <n>)",
		"  ghunk session reload (<session-id> | --repo <path>) [--source <path>] -- diff [ref]",
		"  ghunk session comment add (<session-id> | --repo <path>) --file <path> (--old-line <n> | --new-line <n>) --summary <text>",
		"  ghunk session comment apply (<session-id> | --repo <path>) --stdin",
		"  ghunk session comment list (<session-id> | --repo <path>) [--type <live|all|ai|agent|user>]",
		"  ghunk session comment rm (<session-id> | --repo <path>) <comment-id>",
		"  ghunk session comment clear (<session-id> | --repo <path>) --yes",
		"",
	}, "\n")
}

func commentHelp() string {
	return "Usage: ghunk session comment <add|apply|list|rm|clear> ...\n"
}
