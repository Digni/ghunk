// Package render turns the diff model into themed, terminal-ready rows shared
// by the static pager and the interactive TUI.
package render

import (
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/theme"
)

// Span is a run of text with an optional foreground hex color.
type Span struct {
	Text string
	FG   string
}

var lexerCache sync.Map // language -> chroma.Lexer

func lexerFor(language string) chroma.Lexer {
	if language == "" {
		return nil
	}
	if v, ok := lexerCache.Load(language); ok {
		if v == nil {
			return nil
		}
		return v.(chroma.Lexer)
	}
	l := lexers.Get(language)
	if l != nil {
		l = chroma.Coalesce(l)
	}
	lexerCache.Store(language, l)
	return l
}

// tokenizeBlock highlights a multi-line block and returns the styled spans for
// each line. Tokenizing the whole block (rather than line by line) keeps
// multi-line constructs — block comments, multi-line strings — correct.
func tokenizeBlock(text, language string, th theme.Theme) [][]Span {
	wantLines := strings.Count(text, "\n") + 1
	plain := func() [][]Span {
		out := make([][]Span, 0, wantLines)
		for _, l := range strings.Split(text, "\n") {
			out = append(out, []Span{{Text: l}})
		}
		return out
	}

	lex := lexerFor(language)
	if lex == nil {
		return plain()
	}
	it, err := lex.Tokenise(nil, text)
	if err != nil {
		return plain()
	}

	var lines [][]Span
	var cur []Span
	for _, tok := range it.Tokens() {
		fg := colorForToken(tok.Type, th)
		parts := strings.Split(tok.Value, "\n")
		for j, part := range parts {
			if j > 0 {
				lines = append(lines, cur)
				cur = nil
			}
			if part != "" {
				cur = append(cur, Span{Text: part, FG: fg})
			}
		}
	}
	lines = append(lines, cur)

	// Some lexers append a trailing newline; trim to the expected line count.
	if len(lines) > wantLines {
		lines = lines[:wantLines]
	}
	for len(lines) < wantLines {
		lines = append(lines, nil)
	}
	return lines
}

// lineSpans returns the styled spans for one line, falling back to a plain span.
func lineSpans(spans [][]Span, idx int, fallback string) []Span {
	if idx >= 0 && idx < len(spans) && len(spans[idx]) > 0 {
		return spans[idx]
	}
	return []Span{{Text: fallback}}
}

// HighlightHunk returns syntax spans for every line in a hunk, indexed parallel
// to h.Lines. Old-side (deletion) lines are tokenized within the reconstructed
// old text and new-side (addition/context) lines within the new text, so each
// side highlights with full multi-line context. Spans operate on tab-expanded
// text to share coordinates with the renderer and word-diff emphasis.
func HighlightHunk(lines []model.DiffLine, language string, th theme.Theme) [][]Span {
	var oldLines, newLines []string
	oldPos := make([]int, len(lines))
	newPos := make([]int, len(lines))
	for i, l := range lines {
		text := expandTabs(l.Text)
		switch l.Kind {
		case model.LineDeletion:
			oldPos[i] = len(oldLines)
			oldLines = append(oldLines, text)
			newPos[i] = -1
		case model.LineAddition:
			newPos[i] = len(newLines)
			newLines = append(newLines, text)
			oldPos[i] = -1
		default: // context appears on both sides
			oldPos[i] = len(oldLines)
			newPos[i] = len(newLines)
			oldLines = append(oldLines, text)
			newLines = append(newLines, text)
		}
	}

	oldSpans := tokenizeBlock(strings.Join(oldLines, "\n"), language, th)
	newSpans := tokenizeBlock(strings.Join(newLines, "\n"), language, th)

	out := make([][]Span, len(lines))
	for i, l := range lines {
		switch l.Kind {
		case model.LineDeletion:
			out[i] = lineSpans(oldSpans, oldPos[i], expandTabs(l.Text))
		default:
			out[i] = lineSpans(newSpans, newPos[i], expandTabs(l.Text))
		}
	}
	return out
}

func colorForToken(t chroma.TokenType, th theme.Theme) string {
	switch {
	case t.InCategory(chroma.Keyword):
		if t == chroma.KeywordType {
			return th.Type
		}
		return th.Keyword
	case t.InCategory(chroma.LiteralString):
		return th.String
	case t.InCategory(chroma.Comment):
		return th.Comment
	case t.InCategory(chroma.LiteralNumber):
		return th.Number
	case t == chroma.NameFunction || t == chroma.NameBuiltin:
		return th.Function
	case t == chroma.NameAttribute || t == chroma.NameProperty || t == chroma.NameTag:
		return th.Property
	case t == chroma.NameClass || t == chroma.NameNamespace:
		return th.Type
	case t.InCategory(chroma.Operator) || t.InCategory(chroma.Punctuation):
		return th.Punctuation
	}
	return ""
}
