package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func moveRow(key string, row *int, count, page int) bool {
	switch key {
	case "j", "down":
		*row++
	case "k", "up":
		*row--
	case "pgdown":
		*row += page
	case "pgup":
		*row -= page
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

func (m model) listCapacity() int {
	// Header, one line of breathing room, and footer.
	n := m.height - 3
	if m.status != "" {
		n--
	}
	if m.mode == settingEdit {
		n--
	}
	return max(1, n)
}

func selectionLine(text string, selected bool, accent lipgloss.Style) string {
	if selected {
		return accent.Render("▸ " + text)
	}
	return "  " + text
}

// Keep the selected entry visible and leave room for the action keys.
func (m model) listView(title string, rows []string, empty string, actions []shortcut, accent, muted lipgloss.Style) string {
	lines := []string{m.header(title, "", accent, muted), ""}
	n := m.listCapacity()
	start := min(m.panelRow, max(0, len(rows)-1)) / n * n
	for i := start; i < min(start+n, len(rows)); i++ {
		lines = append(lines, selectionLine(rows[i], i == m.panelRow, accent))
	}
	if len(rows) == 0 {
		lines = append(lines, muted.Render("  "+empty))
		actions = nil
	}
	if m.mode == settingEdit {
		lines = append(lines, m.input.View())
	}
	if m.status != "" {
		lines = append(lines, muted.Render(clean(m.status)))
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, max(1, m.width), "…")
	}
	if m.mode == settingEdit {
		return m.withFooter(lines, "EDIT", []shortcut{{"Enter", "save"}, {"Esc", "cancel"}, {"F1", "help"}}, accent, muted)
	}
	actions = append(actions, shortcut{"Esc", "back"})
	if len(rows) > 1 {
		actions = append(actions, shortcut{"j/k", "move"})
	}
	actions = append(actions, shortcut{"?", "help"}, shortcut{":", "commands"})
	return m.withFooter(lines, "", actions, accent, muted)
}

func (m model) downloadsView(accent, muted lipgloss.Style) string {
	var rows []string
	for _, key := range slices.Sorted(maps.Keys(m.history)) {
		rows = append(rows, clean(filepath.Base(key)+"   "+m.history[key].LocalPath))
	}
	return m.listView("  Downloads", rows, "No tracked downloads yet.", []shortcut{{"o", "open"}, {"d", "remove missing"}}, accent, muted)
}

type libraryNotice string

func (m *model) downloadsKey(key string) tea.Cmd {
	keys := slices.Sorted(maps.Keys(m.history))
	if key == "esc" {
		m.mode = normal
		return nil
	}
	if moveRow(key, &m.panelRow, len(keys), m.listCapacity()) || len(keys) == 0 {
		return nil
	}
	r := m.history[keys[m.panelRow]]
	switch key {
	case "enter", "o", "shift+enter":
		ctx, cfg := m.ctx, m.cfg
		return func() tea.Msg {
			if !r.verified(ctx) {
				return libraryNotice("File missing or changed; download it again from the archive")
			}
			return openFile(r.LocalPath, cfg)()
		}
	case "d":
		m.removeMissing()
	}
	return nil
}

func (m *model) removeMissing() {
	removed, skipped := 0, 0
	for key, record := range m.history {
		if m.progress != nil && key == m.activePath {
			continue
		}
		_, err := os.Lstat(record.LocalPath)
		if err == nil {
			continue
		}
		if !os.IsNotExist(err) {
			skipped++
			continue
		}
		path := filepath.Join(m.historyDir(), recordName(key))
		data, err := os.ReadFile(path)
		if err == nil {
			var current downloadRecord
			if json.Unmarshal(data, &current) != nil || current != record {
				skipped++
				continue
			}
			err = os.Remove(path)
		}
		if err != nil && !os.IsNotExist(err) {
			skipped++
			continue
		}
		delete(m.history, key)
		removed++
	}
	m.panelRow = max(0, min(m.panelRow, len(m.history)-1))
	m.status = fmt.Sprintf("Removed %d missing download entries", removed)
	if skipped > 0 {
		m.status += fmt.Sprintf(" · %d could not be checked", skipped)
	}
}
