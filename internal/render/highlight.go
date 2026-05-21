// Package render turns the diff model into themed, terminal-ready rows shared
// by the static pager and the interactive TUI.
package render

import (
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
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

// Highlight tokenizes a single line of code and maps tokens onto theme colors.
// Per-line tokenization is approximate for multi-line constructs but adequate
// for diff rendering.
func Highlight(line, language string, th theme.Theme) []Span {
	lex := lexerFor(language)
	if lex == nil || strings.TrimSpace(line) == "" {
		return []Span{{Text: line}}
	}
	it, err := lex.Tokenise(nil, line)
	if err != nil {
		return []Span{{Text: line}}
	}
	var spans []Span
	for _, tok := range it.Tokens() {
		if tok.Value == "" {
			continue
		}
		spans = append(spans, Span{Text: tok.Value, FG: colorForToken(tok.Type, th)})
	}
	if len(spans) == 0 {
		return []Span{{Text: line}}
	}
	return spans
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
