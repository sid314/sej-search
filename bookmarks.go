package main

import (
	"maps"
	"slices"

	"charm.land/lipgloss/v2"
)

func (m *model) bookmark(name string) {
	query := m.query
	if query == "" && len(m.results) > 0 {
		codes := m.files[m.results[m.selected]].Course.Codes
		if len(codes) > 0 {
			query = "course:" + codes[0]
		}
	}
	if query == "" {
		m.status = "Apply a search or select a file with a course code first"
		return
	}
	if name == "" {
		name = query
	}
	cfg := m.cfg
	cfg.Bookmarks = maps.Clone(cfg.Bookmarks)
	if cfg.Bookmarks == nil {
		cfg.Bookmarks = make(map[string]string)
	}
	cfg.Bookmarks[name] = query
	if m.applyConfig(cfg) {
		m.status = "Saved bookmark: " + name
	}
}

func (m model) bookmarksView(accent, muted lipgloss.Style) string {
	var rows []string
	for _, name := range slices.Sorted(maps.Keys(m.cfg.Bookmarks)) {
		text := name
		if query := m.cfg.Bookmarks[name]; query != name {
			text += "   " + query
		}
		rows = append(rows, text)
	}
	if len(rows) == 0 {
		rows = []string{"No bookmarks. Use :bookmark [name] to save a query or course."}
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
