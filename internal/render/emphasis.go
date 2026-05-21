package render

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/theme"
	"github.com/lucasb-eyer/go-colorful"
)

// emRange is a half-open rune range [Start, End) to emphasize within a line.
// A zero-value range (Start == End) means no emphasis.
type emRange struct {
	Start int
	End   int
}

func (e emRange) active() bool { return e.End > e.Start }

// computeEmphasis pairs each deletion with the corresponding addition in the
// same change run and marks the differing middle of each line (the part outside
// the common prefix and suffix). Indexed parallel to lines, on tab-expanded
// text so it shares coordinates with HighlightHunk and the renderer.
func computeEmphasis(lines []model.DiffLine) []emRange {
	em := make([]emRange, len(lines))
	i := 0
	for i < len(lines) {
		if lines[i].Kind != model.LineDeletion {
			i++
			continue
		}
		dStart := i
		for i < len(lines) && lines[i].Kind == model.LineDeletion {
			i++
		}
		dEnd := i
		aStart := i
		for i < len(lines) && lines[i].Kind == model.LineAddition {
			i++
		}
		aEnd := i

		n := dEnd - dStart
		if aEnd-aStart < n {
			n = aEnd - aStart
		}
		for k := 0; k < n; k++ {
			oldText := expandTabs(lines[dStart+k].Text)
			newText := expandTabs(lines[aStart+k].Text)
			oldRange, newRange := changedRanges(oldText, newText)
			em[dStart+k] = oldRange
			em[aStart+k] = newRange
		}
	}
	return em
}

// changedRanges returns the differing middle of each side after stripping the
// common prefix and suffix. Identical lines yield inactive ranges.
func changedRanges(oldText, newText string) (emRange, emRange) {
	o := []rune(oldText)
	n := []rune(newText)
	if string(o) == string(n) {
		return emRange{}, emRange{}
	}

	prefix := 0
	for prefix < len(o) && prefix < len(n) && o[prefix] == n[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(o)-prefix && suffix < len(n)-prefix &&
		o[len(o)-1-suffix] == n[len(n)-1-suffix] {
		suffix++
	}
	return emRange{Start: prefix, End: len(o) - suffix}, emRange{Start: prefix, End: len(n) - suffix}
}

// emphasisBg blends a content background toward an accent color to produce the
// brighter background used for emphasized word-diff spans.
func emphasisBg(contentBg, accent string) string {
	base, err1 := colorful.Hex(contentBg)
	acc, err2 := colorful.Hex(accent)
	if err1 != nil || err2 != nil {
		return contentBg
	}
	return base.BlendLab(acc, 0.30).Clamped().Hex()
}

// emphasisColors returns the emphasis background for a line kind under a theme.
func emphasisColors(kind model.LineKind, th theme.Theme) string {
	switch kind {
	case model.LineAddition:
		return emphasisBg(th.AddedContentBg, th.AddedSign)
	case model.LineDeletion:
		return emphasisBg(th.RemovedContentBg, th.RemovedSign)
	default:
		return th.ContextContentBg
	}
}

var _ = lipgloss.Width
