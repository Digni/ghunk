package render

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/theme"
)

// tabWidth matches the original DIFF_CODE_TAB_WIDTH.
const tabWidth = 2

// RowKind classifies a rendered row.
type RowKind int

const (
	RowFileHeader RowKind = iota
	RowHunkHeader
	RowCode
	RowCollapsed
	RowNote
	RowSpacer
)

// Row is one fully-styled terminal line plus navigation metadata.
type Row struct {
	Kind      RowKind
	FileID    string
	FileIndex int
	HunkIndex int
	Text      string
	// AnchorOld/AnchorNew carry the line numbers for navigation lookups.
	AnchorOld int
	AnchorNew int
}

// Options controls how a changeset is rendered.
type Options struct {
	Mode            model.LayoutMode
	Width           int
	ShowLineNumbers bool
	WrapLines       bool
	ShowHunkHeaders bool
	ShowAgentNotes  bool
}

// BuildChangeset renders every file in a changeset to a flat row slice.
func BuildChangeset(cs model.Changeset, th theme.Theme, opts Options) []Row {
	var rows []Row
	for fi, f := range cs.Files {
		rows = append(rows, BuildFile(f, fi, th, opts)...)
	}
	return rows
}

// BuildFile renders one file (header + hunks) to rows.
func BuildFile(f model.DiffFile, fileIndex int, th theme.Theme, opts Options) []Row {
	width := opts.Width
	if width <= 0 {
		width = 120
	}
	rows := []Row{fileHeaderRow(f, fileIndex, th, width)}

	if f.IsBinary {
		rows = append(rows, Row{Kind: RowCode, FileID: f.ID, FileIndex: fileIndex, Text: padBg("  Binary file — diff not shown", th.ContextBg, th.Comment, width)})
		return rows
	}
	if f.IsTooLarge {
		rows = append(rows, Row{Kind: RowCode, FileID: f.ID, FileIndex: fileIndex, Text: padBg("  File too large to display", th.ContextBg, th.Comment, width)})
		return rows
	}

	useSplit := opts.Mode == model.LayoutSplit
	digits := lineNumberDigits(f.Metadata)

	for hi, h := range f.Metadata.Hunks {
		if opts.ShowHunkHeaders {
			rows = append(rows, hunkHeaderRow(f, fileIndex, hi, h, th, width))
		}
		if useSplit {
			rows = append(rows, splitHunkRows(f, fileIndex, hi, h, th, opts, digits, width)...)
		} else {
			rows = append(rows, stackHunkRows(f, fileIndex, hi, h, th, opts, digits, width)...)
		}
		if opts.ShowAgentNotes {
			rows = append(rows, agentNoteRows(f, fileIndex, hi, h, th, width)...)
		}
	}
	return rows
}

func fileHeaderRow(f model.DiffFile, fileIndex int, th theme.Theme, width int) Row {
	label := f.Path
	if f.PreviousPath != "" && f.PreviousPath != f.Path {
		label = f.PreviousPath + " → " + f.Path
	}
	tag := ""
	switch f.Metadata.Type {
	case model.ChangeNew:
		tag = " (new)"
	case model.ChangeDeleted:
		tag = " (deleted)"
	case model.ChangeRename:
		tag = " (renamed)"
	}
	stat := fmt.Sprintf("  +%d -%d", f.Stats.Additions, f.Stats.Deletions)
	text := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(th.Text)).Render(label + tag)
	text += lipgloss.NewStyle().Foreground(lipgloss.Color(th.LineNumberFg)).Render(stat)
	styled := lipgloss.NewStyle().Background(lipgloss.Color(th.Panel)).Width(width).Render(text)
	return Row{Kind: RowFileHeader, FileID: f.ID, FileIndex: fileIndex, Text: styled}
}

func hunkHeaderRow(f model.DiffFile, fileIndex, hunkIndex int, h model.Hunk, th theme.Theme, width int) Row {
	text := h.HunkSpecs
	if h.HunkContext != "" {
		text += " " + h.HunkContext
	}
	styled := lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.LineNumberFg)).
		Background(lipgloss.Color(th.ContextBg)).
		Width(width).Render(text)
	return Row{Kind: RowHunkHeader, FileID: f.ID, FileIndex: fileIndex, HunkIndex: hunkIndex, Text: styled}
}

// stackHunkRows renders unified (stacked) rows: sign + old/new gutters + code.
func stackHunkRows(f model.DiffFile, fileIndex, hunkIndex int, h model.Hunk, th theme.Theme, opts Options, digits, width int) []Row {
	var rows []Row
	gutter := 0
	if opts.ShowLineNumbers {
		gutter = digits*2 + 3 // "old new "
	}
	codeWidth := width - 1 - gutter
	if codeWidth < 1 {
		codeWidth = 1
	}

	spans := HighlightHunk(h.Lines, f.Language, th)
	emph := computeEmphasis(h.Lines)

	for idx, line := range h.Lines {
		sign, signFg, bg, contentBg := lineColors(line.Kind, th)
		var b strings.Builder
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(signFg)).Background(lipgloss.Color(bg)).Render(sign))
		if opts.ShowLineNumbers {
			b.WriteString(gutterCell(line.OldLineNumber, line.NewLineNumber, digits, th))
		}
		b.WriteString(renderSpans(spans[idx], th.Text, contentBg, emphasisColors(line.Kind, th), emph[idx], codeWidth, opts.WrapLines))
		rows = append(rows, Row{
			Kind: RowCode, FileID: f.ID, FileIndex: fileIndex, HunkIndex: hunkIndex,
			Text: b.String(), AnchorOld: line.OldLineNumber, AnchorNew: line.NewLineNumber,
		})
	}
	return rows
}

// splitHunkRows renders side-by-side old|new columns.
func splitHunkRows(f model.DiffFile, fileIndex, hunkIndex int, h model.Hunk, th theme.Theme, opts Options, digits, width int) []Row {
	type cell struct {
		kind model.LineKind
		num  int
		src  int // index into h.Lines, -1 for empty padding
	}
	// Pair contiguous deletions with additions; context aligns on both sides.
	var left, right []cell
	i := 0
	for i < len(h.Lines) {
		l := h.Lines[i]
		switch l.Kind {
		case model.LineContext:
			left = append(left, cell{model.LineContext, l.OldLineNumber, i})
			right = append(right, cell{model.LineContext, l.NewLineNumber, i})
			i++
		default:
			// Gather a run of deletions then additions.
			var d, a []cell
			for i < len(h.Lines) && h.Lines[i].Kind == model.LineDeletion {
				d = append(d, cell{model.LineDeletion, h.Lines[i].OldLineNumber, i})
				i++
			}
			for i < len(h.Lines) && h.Lines[i].Kind == model.LineAddition {
				a = append(a, cell{model.LineAddition, h.Lines[i].NewLineNumber, i})
				i++
			}
			n := len(d)
			if len(a) > n {
				n = len(a)
			}
			for k := 0; k < n; k++ {
				if k < len(d) {
					left = append(left, d[k])
				} else {
					left = append(left, cell{kind: "empty", src: -1})
				}
				if k < len(a) {
					right = append(right, a[k])
				} else {
					right = append(right, cell{kind: "empty", src: -1})
				}
			}
		}
	}

	spans := HighlightHunk(h.Lines, f.Language, th)
	emph := computeEmphasis(h.Lines)

	gutter := 0
	if opts.ShowLineNumbers {
		gutter = digits + 1
	}
	half := (width - 1) / 2
	colCode := half - 1 - gutter
	if colCode < 1 {
		colCode = 1
	}

	var rows []Row
	for idx := range left {
		lc := left[idx]
		rc := right[idx]
		leftStr := splitCell(lc.kind, lc.num, lc.src, spans, emph, th, digits, colCode, opts)
		rightStr := splitCell(rc.kind, rc.num, rc.src, spans, emph, th, digits, colCode, opts)
		sep := lipgloss.NewStyle().Background(lipgloss.Color(th.Background)).Render(" ")
		rows = append(rows, Row{
			Kind: RowCode, FileID: f.ID, FileIndex: fileIndex, HunkIndex: hunkIndex,
			Text: leftStr + sep + rightStr, AnchorOld: lc.num, AnchorNew: rc.num,
		})
	}
	return rows
}

func splitCell(kind model.LineKind, num, src int, spans [][]Span, emph []emRange, th theme.Theme, digits, codeWidth int, opts Options) string {
	if kind == "empty" || src < 0 {
		return padBg("", th.ContextBg, th.Text, 1+condInt(opts.ShowLineNumbers, digits+1)+codeWidth)
	}
	sign, signFg, bg, contentBg := lineColors(kind, th)
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(signFg)).Background(lipgloss.Color(bg)).Render(sign))
	if opts.ShowLineNumbers {
		b.WriteString(numCell(num, digits, th))
	}
	lineSp := []Span{}
	if src < len(spans) {
		lineSp = spans[src]
	}
	em := emRange{}
	if src < len(emph) {
		em = emph[src]
	}
	b.WriteString(renderSpans(lineSp, th.Text, contentBg, emphasisColors(kind, th), em, codeWidth, opts.WrapLines))
	return b.String()
}

func agentNoteRows(f model.DiffFile, fileIndex, hunkIndex int, h model.Hunk, th theme.Theme, width int) []Row {
	if f.Agent == nil {
		return nil
	}
	var rows []Row
	for _, ann := range f.Agent.Annotations {
		if !annotationInHunk(ann, h) {
			continue
		}
		head := "  ▸ " + ann.Summary
		rows = append(rows, Row{Kind: RowNote, FileID: f.ID, FileIndex: fileIndex, HunkIndex: hunkIndex,
			Text: lipgloss.NewStyle().Foreground(lipgloss.Color(th.Function)).Background(lipgloss.Color(th.Panel)).Width(width).Render(head)})
		if ann.Rationale != "" {
			rows = append(rows, Row{Kind: RowNote, FileID: f.ID, FileIndex: fileIndex, HunkIndex: hunkIndex,
				Text: lipgloss.NewStyle().Foreground(lipgloss.Color(th.Comment)).Background(lipgloss.Color(th.Panel)).Width(width).Render("    " + ann.Rationale)})
		}
	}
	return rows
}

func annotationInHunk(ann model.AgentAnnotation, h model.Hunk) bool {
	overlaps := func(r *[2]int, start, count int) bool {
		if r == nil {
			return false
		}
		return r[0] <= start+count-1 && r[1] >= start
	}
	return overlaps(ann.NewRange, h.AdditionStart, h.AdditionCount) ||
		overlaps(ann.OldRange, h.DeletionStart, h.DeletionCount)
}

// --- helpers ---

func lineColors(kind model.LineKind, th theme.Theme) (sign, signFg, bg, contentBg string) {
	switch kind {
	case model.LineAddition:
		return "+", th.AddedSign, th.AddedBg, th.AddedContentBg
	case model.LineDeletion:
		return "-", th.RemovedSign, th.RemovedBg, th.RemovedContentBg
	default:
		return " ", th.LineNumberFg, th.ContextBg, th.ContextContentBg
	}
}

func gutterCell(oldNum, newNum, digits int, th theme.Theme) string {
	render := func(n int) string {
		if n == 0 {
			return strings.Repeat(" ", digits)
		}
		return fmt.Sprintf("%*d", digits, n)
	}
	body := render(oldNum) + " " + render(newNum) + " "
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.LineNumberFg)).Background(lipgloss.Color(th.LineNumberBg)).Render(body)
}

func numCell(n, digits int, th theme.Theme) string {
	body := strings.Repeat(" ", digits) + " "
	if n != 0 {
		body = fmt.Sprintf("%*d ", digits, n)
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.LineNumberFg)).Background(lipgloss.Color(th.LineNumberBg)).Render(body)
}

// renderSpans lays out pre-highlighted spans over the diff background, applying
// the emphasis background to runes inside the word-diff range, then pads or
// truncates to codeWidth.
func renderSpans(spans []Span, defaultFg, bg, emphBg string, em emRange, codeWidth int, wrap bool) string {
	var b strings.Builder
	used := 0 // display columns consumed
	pos := 0  // rune index across all spans
	truncated := false

	emit := func(text, fg, segBg string) {
		if text == "" || truncated {
			return
		}
		if !wrap && used+lipgloss.Width(text) > codeWidth {
			text = truncateToWidth(text, codeWidth-used)
			truncated = true
		}
		if text == "" {
			return
		}
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(fg)).Background(lipgloss.Color(segBg)).Render(text))
		used += lipgloss.Width(text)
	}

	for _, sp := range spans {
		if truncated {
			break
		}
		fg := sp.FG
		if fg == "" {
			fg = defaultFg
		}
		runes := []rune(sp.Text)
		segStart := 0
		curEmph := em.active() && inRange(em, pos)
		for k := 0; k <= len(runes); k++ {
			atEnd := k == len(runes)
			next := false
			if !atEnd {
				next = em.active() && inRange(em, pos+k)
			}
			if atEnd || next != curEmph {
				segBg := bg
				if curEmph {
					segBg = emphBg
				}
				emit(string(runes[segStart:k]), fg, segBg)
				segStart = k
				curEmph = next
			}
		}
		pos += len(runes)
	}

	if used < codeWidth {
		b.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(bg)).Render(strings.Repeat(" ", codeWidth-used)))
	}
	return b.String()
}

func inRange(em emRange, idx int) bool { return idx >= em.Start && idx < em.End }

func padBg(text, bg, fg string, width int) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(fg)).Background(lipgloss.Color(bg)).Width(width).Render(text)
}

func expandTabs(s string) string {
	return strings.ReplaceAll(s, "\t", strings.Repeat(" ", tabWidth))
}

func truncateToWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	runes := []rune(s)
	var b strings.Builder
	used := 0
	for _, r := range runes {
		rw := lipgloss.Width(string(r))
		if used+rw > w {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	return b.String()
}

func lineNumberDigits(meta model.FileDiffMetadata) int {
	max := 1
	for _, h := range meta.Hunks {
		if e := h.DeletionStart + h.DeletionCount; e > max {
			max = e
		}
		if e := h.AdditionStart + h.AdditionCount; e > max {
			max = e
		}
	}
	return len(strconv.Itoa(max))
}

func condInt(cond bool, v int) int {
	if cond {
		return v
	}
	return 0
}
