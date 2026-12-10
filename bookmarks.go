package main

import (
	"maps"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func (m model) bookmarkQuery() string {
	if m.mode == searchMode {
		return m.input.Value()
	}
	return m.query
}

func (m *model) promptBookmark() tea.Cmd {
	if strings.TrimSpace(m.bookmarkQuery()) == "" {
		m.status = "Enter a search to bookmark first"
		return nil
	}
	name := textinput.New()
	name.SetVirtualCursor(true)
	name.Prompt = "Bookmark name: "
	name.SetWidth(max(1, m.width-18))
	m.bookmarkName = &name
	return name.Focus()
}

func (m *model) saveBookmark() {
	name := strings.TrimSpace(m.bookmarkName.Value())
	if name == "" {
		m.status = "Enter a bookmark name"
		return
	}
	cfg := m.cfg
	cfg.Bookmarks = maps.Clone(cfg.Bookmarks)
	if cfg.Bookmarks == nil {
		cfg.Bookmarks = make(map[string]string)
	}
	cfg.Bookmarks[name] = m.bookmarkQuery()
	if m.applyConfig(cfg) {
		m.status = "Saved bookmark: " + name
		m.bookmarkName = nil
	}
}

func (m model) bookmarksView(accent, muted lipgloss.Style) string {
	var rows []string
	for _, name := range slices.Sorted(maps.Keys(m.cfg.Bookmarks)) {
		text := name
		if query := m.cfg.Bookmarks[name]; query != name {
			text += "   " + query
		}
		rows = append(rows, clean(text))
	}
	if len(rows) == 0 {
		rows = []string{"No bookmarks. Press Ctrl+S on a search to save it."}
	}
	return m.listView("  Bookmarks", rows, "Enter apply · d remove · j/k move · Esc back", accent, muted)
}

func (m *model) bookmarksKey(key string) {
	keys := slices.Sorted(maps.Keys(m.cfg.Bookmarks))
	if key == "esc" {
		m.mode = normal
		return
	}
	if moveRow(key, &m.panelRow, len(keys)) || len(keys) == 0 {
		return
	}
	name := keys[m.panelRow]
	switch key {
	case "enter":
		m.query = m.cfg.Bookmarks[name]
		m.filter(m.query)
		m.mode = normal
		m.status = ""
	case "d":
		cfg := m.cfg
		cfg.Bookmarks = maps.Clone(cfg.Bookmarks)
		delete(cfg.Bookmarks, name)
		if m.applyConfig(cfg) {
			m.panelRow = max(0, min(m.panelRow, len(cfg.Bookmarks)-1))
			m.status = "Removed bookmark: " + name
		}
	}
}
