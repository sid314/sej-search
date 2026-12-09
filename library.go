package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func moveRow(key string, row *int, count int) bool {
	switch key {
	case "j", "down":
		*row++
	case "k", "up":
		*row--
	case "G", "end":
		*row = count - 1
	case "home":
		*row = 0
	default:
		return false
	}
	*row = max(0, min(*row, count-1))
	return true
}

// Keep the selected entry visible and leave room for the action keys.
func (m model) listView(title string, rows []string, help string, accent, muted lipgloss.Style) string {
	lines := []string{accent.Render(title)}
	if m.status != "" {
		lines = append(lines, muted.Render(clean(m.status)))
	}
	if m.mode == locateMode {
		lines = append(lines, m.input.View())
	}
	n := max(1, m.height-len(lines)-1)
	start := min(m.panelRow, max(0, len(rows)-1)) / n * n
	for i := start; i < min(start+n, len(rows)); i++ {
		s := clean(rows[i])
		if i == m.panelRow {
			lines = append(lines, accent.Render("› "+s))
		} else {
			lines = append(lines, "  "+s)
		}
	}
	lines = append(lines, muted.Render(help))
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, max(1, m.width), "…")
	}
	return strings.Join(lines, "\n")
}

func (m model) downloadsView(accent, muted lipgloss.Style) string {
	var rows []string
	for _, key := range slices.Sorted(maps.Keys(m.history)) {
		rows = append(rows, filepath.Base(key)+"   "+m.history[key].LocalPath)
	}
	help := "j/k move · Enter open · f folder · l locate · Esc back"
	if len(rows) == 0 {
		rows = []string{"No tracked downloads yet."}
		help = "Esc back"
	}
	if m.mode == locateMode {
		help = "Enter verify path · Esc cancel"
	}
	return m.listView("  Downloads", rows, help, accent, muted)
}

type located struct{ old, updated downloadRecord }
type libraryNotice string

func (m *model) downloadsKey(v tea.KeyPressMsg, key string) tea.Cmd {
	keys := slices.Sorted(maps.Keys(m.history))
	if m.mode == locateMode {
		if key != "enter" && key != "esc" {
			return m.edit(v)
		}
		m.mode = downloadsMode
		m.input.Blur()
		if key == "esc" {
			return nil
		}
		record := m.history[m.locating]
		path := strings.TrimSpace(m.input.Value())
		if strings.HasPrefix(path, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				m.status = err.Error()
				return nil
			}
			path = filepath.Join(home, path[2:])
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			m.status = err.Error()
			return nil
		}
		ctx := m.ctx
		return func() tea.Msg {
			updated := record
			updated.LocalPath = abs
			if !updated.verified(ctx) {
				return libraryNotice("File missing or contents do not match the saved copy")
			}
			return located{record, updated}
		}
	}
	if key == "esc" {
		m.mode = normal
		return nil
	}
	if moveRow(key, &m.panelRow, len(keys)) || len(keys) == 0 {
		return nil
	}
	r := m.history[keys[m.panelRow]]
	switch key {
	case "enter", "o", "shift+enter":
		ctx, cfg := m.ctx, m.cfg
		return func() tea.Msg {
			if !r.verified(ctx) {
				return libraryNotice("File missing or changed; press l to locate the matching copy")
			}
			return openFile(r.LocalPath, cfg)()
		}
	case "f":
		dir := filepath.Dir(r.LocalPath)
		if _, err := os.Stat(dir); err != nil {
			m.status = err.Error()
			return nil
		}
		return openFile(dir, config{})
	case "l":
		m.mode, m.locating = locateMode, r.ArchivePath
		m.input.Prompt = "New path: "
		m.input.Placeholder = ""
		m.input.SetValue(r.LocalPath)
		m.input.CursorEnd()
		return m.input.Focus()
	}
	return nil
}

func (m *model) applyLocation(v located) {
	if m.history[v.old.ArchivePath] != v.old {
		m.status = "Download record changed; try again"
		return
	}
	data, err := json.Marshal(v.updated)
	if err == nil {
		err = writeAtomic(filepath.Join(m.historyDir(), recordName(v.old.ArchivePath)), data)
	}
	if err != nil {
		m.status = fmt.Sprintf("Could not update history: %v", err)
		return
	}
	m.history[v.old.ArchivePath] = v.updated
	m.status = "Updated local path"
}
