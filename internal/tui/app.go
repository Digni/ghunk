// Package tui implements the interactive review viewer with Bubble Tea: a
// multi-file review stream with sidebar navigation, scrolling, hunk navigation,
// and live layout/theme toggles. It replaces the original OpenTUI+Pierre stack.
package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/render"
	"github.com/digni/ghunk/internal/session"
	"github.com/digni/ghunk/internal/theme"
)

// Model is the Bubble Tea model for the review viewer.
type Model struct {
	boot   model.AppBootstrap
	th     theme.Theme
	mode   model.LayoutMode
	prefs  model.PersistedViewPreferences
	bridge *session.Bridge

	width, height int
	rows          []render.Row
	offset        int
	selectedFile  int

	// fileRowStart maps file index to its first row index in rows.
	fileRowStart map[int]int
	// hunkRows lists row indices that begin a hunk, in document order.
	hunkRows []hunkAnchor
	themeIdx int
}

type hunkAnchor struct {
	fileIndex int
	hunkIndex int
	rowIndex  int
}

// liveComments accumulates broker-applied inline notes for the snapshot.
type liveComments struct {
	items []model.AgentAnnotation
}

// New constructs the TUI model from a bootstrap and resolved preferences.
func New(boot model.AppBootstrap, prefs model.PersistedViewPreferences, th theme.Theme, bridge *session.Bridge) *Model {
	mode := prefs.Mode
	if mode == "" {
		mode = model.LayoutAuto
	}
	m := &Model{
		boot:   boot,
		th:     th,
		mode:   mode,
		prefs:  prefs,
		bridge: bridge,
		width:  120,
		height: 40,
	}
	for i, name := range theme.Names() {
		if name == th.ID {
			m.themeIdx = i
		}
	}
	return m
}

func (m *Model) Init() tea.Cmd { return nil }

func (m *Model) effectiveMode() model.LayoutMode {
	if m.mode == model.LayoutAuto {
		if m.mainWidth() >= 160 {
			return model.LayoutSplit
		}
		return model.LayoutStack
	}
	return m.mode
}

func (m *Model) sidebarWidth() int {
	w := m.width / 4
	if w > 32 {
		w = 32
	}
	if w < 18 {
		w = 18
	}
	return w
}

func (m *Model) mainWidth() int { return m.width - m.sidebarWidth() - 1 }

func (m *Model) bodyHeight() int { return m.height - 2 } // menu + status bars

// rebuild recomputes rows and anchors for the current width/prefs/theme/mode.
func (m *Model) rebuild() {
	opts := render.Options{
		Mode:            m.effectiveMode(),
		Width:           m.mainWidth(),
		ShowLineNumbers: m.prefs.ShowLineNumbers,
		WrapLines:       m.prefs.WrapLines,
		ShowHunkHeaders: m.prefs.ShowHunkHeaders,
		ShowAgentNotes:  m.prefs.ShowAgentNotes,
	}
	m.rows = nil
	m.fileRowStart = map[int]int{}
	m.hunkRows = nil
	for fi, f := range m.boot.Changeset.Files {
		m.fileRowStart[fi] = len(m.rows)
		fileRows := render.BuildFile(f, fi, m.th, opts)
		base := len(m.rows)
		for i, r := range fileRows {
			if r.Kind == render.RowHunkHeader {
				m.hunkRows = append(m.hunkRows, hunkAnchor{fileIndex: fi, hunkIndex: r.HunkIndex, rowIndex: base + i})
			}
		}
		m.rows = append(m.rows, fileRows...)
	}
	m.clampOffset()
}

func (m *Model) clampOffset() {
	maxOffset := len(m.rows) - m.bodyHeight()
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.rebuild()
	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.scroll(-3)
		case tea.MouseButtonWheelDown:
			m.scroll(3)
		}
	case tea.KeyMsg:
		return m.handleKey(msg)
	case navMsg:
		m.navByFileHunk(msg.filePath, msg.hunkIndex)
		m.pushSnapshot()
	case commentMsg:
		m.pushSnapshot()
	}
	return m, nil
}

// navMsg jumps the viewport to a file/hunk (from a broker navigate command).
type navMsg struct {
	filePath  string
	hunkIndex int
}

// commentMsg signals that a live comment was applied via the broker.
type commentMsg struct{}

// navByFileHunk scrolls to the Nth hunk of the named file (0-based hunkIndex).
func (m *Model) navByFileHunk(filePath string, hunkIndex int) {
	for _, a := range m.hunkRows {
		f := m.boot.Changeset.Files[a.fileIndex]
		if (filePath == "" || f.Path == filePath) && a.hunkIndex == hunkIndex {
			m.selectedFile = a.fileIndex
			m.offset = a.rowIndex
			m.clampOffset()
			return
		}
	}
	// Fall back to the file header.
	for fi, f := range m.boot.Changeset.Files {
		if f.Path == filePath {
			m.jumpToFile(fi)
			return
		}
	}
}

func (m *Model) scroll(delta int) {
	m.offset += delta
	m.clampOffset()
}

// jumpToFile scrolls so the given file's header is at the top.
func (m *Model) jumpToFile(fi int) {
	if fi < 0 {
		fi = 0
	}
	if fi >= len(m.boot.Changeset.Files) {
		fi = len(m.boot.Changeset.Files) - 1
	}
	m.selectedFile = fi
	if start, ok := m.fileRowStart[fi]; ok {
		m.offset = start
		m.clampOffset()
	}
}

func (m *Model) View() string {
	if len(m.rows) == 0 {
		m.rebuild()
	}
	menu := m.renderMenuBar()
	body := lipgloss.JoinHorizontal(lipgloss.Top, m.renderSidebar(), m.renderMain())
	status := m.renderStatusBar()
	return menu + "\n" + body + "\n" + status
}

func (m *Model) renderMenuBar() string {
	title := m.boot.Changeset.Title
	if title == "" {
		title = "hunk"
	}
	left := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(m.th.Text)).Render(" " + title)
	right := fmt.Sprintf("%s · %s ", m.th.ID, m.effectiveMode())
	style := lipgloss.NewStyle().Background(lipgloss.Color(m.th.Panel)).Width(m.width)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return style.Render(left + strings.Repeat(" ", gap) + right)
}

func (m *Model) renderSidebar() string {
	w := m.sidebarWidth()
	h := m.bodyHeight()
	var b strings.Builder
	for fi, f := range m.boot.Changeset.Files {
		if fi >= h {
			break
		}
		marker := "  "
		if fi == m.selectedFile {
			marker = "▸ "
		}
		label := truncate(basename(f.Path), w-6)
		stat := fmt.Sprintf(" +%d-%d", f.Stats.Additions, f.Stats.Deletions)
		line := marker + label
		pad := w - lipgloss.Width(line) - lipgloss.Width(stat)
		if pad < 0 {
			pad = 0
		}
		st := lipgloss.NewStyle().Foreground(lipgloss.Color(m.th.Text)).Background(lipgloss.Color(m.th.Panel))
		if fi == m.selectedFile {
			st = st.Foreground(lipgloss.Color(m.th.Function)).Bold(true)
		}
		b.WriteString(st.Width(w).Render(line + strings.Repeat(" ", pad) + lipgloss.NewStyle().Foreground(lipgloss.Color(m.th.LineNumberFg)).Render(stat)))
		b.WriteString("\n")
	}
	// Pad remaining height.
	rendered := strings.Count(b.String(), "\n")
	for i := rendered; i < h; i++ {
		b.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(m.th.Panel)).Width(w).Render(""))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m *Model) renderMain() string {
	h := m.bodyHeight()
	var b strings.Builder
	end := m.offset + h
	if end > len(m.rows) {
		end = len(m.rows)
	}
	for i := m.offset; i < end; i++ {
		b.WriteString(m.rows[i].Text)
		b.WriteString("\n")
	}
	// Pad to full height with background.
	for i := end - m.offset; i < h; i++ {
		b.WriteString(lipgloss.NewStyle().Background(lipgloss.Color(m.th.Background)).Width(m.mainWidth()).Render(""))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m *Model) renderStatusBar() string {
	pct := 0
	if len(m.rows) > 0 {
		pct = int(float64(m.offset) / float64(maxInt(1, len(m.rows))) * 100)
	}
	help := "q quit · ↑/↓ scroll · [ ] hunk · n/p file · s layout · l line# · t theme"
	info := fmt.Sprintf(" %d%% · %d files ", pct, len(m.boot.Changeset.Files))
	style := lipgloss.NewStyle().Background(lipgloss.Color(m.th.LineNumberBg)).Foreground(lipgloss.Color(m.th.LineNumberFg)).Width(m.width)
	gap := m.width - lipgloss.Width(help) - lipgloss.Width(info) - 1
	if gap < 1 {
		gap = 1
	}
	return style.Render(" " + help + strings.Repeat(" ", gap) + info)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	if len(r) > w {
		return string(r[:w])
	}
	return s
}

func basename(p string) string {
	parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return p
	}
	return parts[len(parts)-1]
}
