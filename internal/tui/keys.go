package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/digni/ghunk/internal/model"
	"github.com/digni/ghunk/internal/theme"
)

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c", "esc":
		if m.bridge != nil {
			m.bridge.Close()
		}
		return m, tea.Quit
	case "up", "k":
		m.scroll(-1)
	case "down", "j":
		m.scroll(1)
	case "pgup", "b":
		m.scroll(-m.bodyHeight())
	case "pgdown", " ", "f":
		m.scroll(m.bodyHeight())
	case "g", "home":
		m.offset = 0
	case "G", "end":
		m.offset = len(m.rows)
		m.clampOffset()
	case "]":
		m.nextHunk()
	case "[":
		m.prevHunk()
	case "n":
		m.jumpToFile(m.selectedFile + 1)
	case "p":
		m.jumpToFile(m.selectedFile - 1)
	case "s":
		m.cycleLayout()
	case "l":
		m.prefs.ShowLineNumbers = !m.prefs.ShowLineNumbers
		m.rebuild()
	case "w":
		m.prefs.WrapLines = !m.prefs.WrapLines
		m.rebuild()
	case "a":
		m.prefs.ShowAgentNotes = !m.prefs.ShowAgentNotes
		m.rebuild()
	case "t":
		m.cycleTheme()
	}
	m.syncSelectedFile()
	return m, nil
}

func (m *Model) cycleLayout() {
	switch m.mode {
	case model.LayoutAuto:
		m.mode = model.LayoutSplit
	case model.LayoutSplit:
		m.mode = model.LayoutStack
	default:
		m.mode = model.LayoutAuto
	}
	m.rebuild()
}

func (m *Model) cycleTheme() {
	names := theme.Names()
	m.themeIdx = (m.themeIdx + 1) % len(names)
	m.th = theme.Get(names[m.themeIdx])
	m.rebuild()
}

func (m *Model) nextHunk() {
	for _, a := range m.hunkRows {
		if a.rowIndex > m.offset {
			m.offset = a.rowIndex
			m.clampOffset()
			return
		}
	}
}

func (m *Model) prevHunk() {
	var target = -1
	for _, a := range m.hunkRows {
		if a.rowIndex < m.offset {
			target = a.rowIndex
		} else {
			break
		}
	}
	if target >= 0 {
		m.offset = target
		m.clampOffset()
	}
}

// syncSelectedFile keeps the sidebar marker aligned with the scroll position.
func (m *Model) syncSelectedFile() {
	for fi := len(m.boot.Changeset.Files) - 1; fi >= 0; fi-- {
		if start, ok := m.fileRowStart[fi]; ok && start <= m.offset {
			m.selectedFile = fi
			return
		}
	}
}
