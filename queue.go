package main

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type failedDownload struct {
	file file
	open bool
	err  error
}

func (m model) queueView(accent, muted lipgloss.Style) string {
	var rows []string
	if m.progress != nil {
		rows = append(rows, "Active   "+m.downloading+"   "+size(m.progress.Load()))
	}
	for _, f := range m.queue {
		rows = append(rows, "Waiting  "+f.Name)
	}
	for _, failure := range m.failed {
		rows = append(rows, "Failed   "+failure.file.Name+"   "+failure.err.Error())
	}
	help := "j/k move · d remove/cancel · r retry failed · Esc back"
	if len(rows) == 0 {
		rows = []string{"Queue is empty."}
		help = "Esc back"
	}
	return m.listView("  Download queue", rows, help, accent, muted)
}

func (m *model) queueKey(key string) tea.Cmd {
	active := 0
	if m.progress != nil {
		active = 1
	}
	count := active + len(m.queue) + len(m.failed)
	m.panelRow = max(0, min(m.panelRow, count-1))
	if key == "esc" {
		m.mode = normal
		return nil
	}
	if moveRow(key, &m.panelRow, count) || count == 0 {
		return nil
	}
	i := m.panelRow - active
	switch {
	case i < 0:
		if key == "d" {
			m.cancel()
		}
	case i < len(m.queue):
		if key == "d" {
			delete(m.openAfter, m.queue[i].Path)
			m.queue = slices.Delete(m.queue, i, i+1)
		}
	default:
		i -= len(m.queue)
		item := m.failed[i]
		switch key {
		case "d":
			m.failed = slices.Delete(m.failed, i, i+1)
		case "r":
			m.failed = slices.Delete(m.failed, i, i+1)
			m.queue = append(m.queue, item.file)
			if item.open {
				if m.openAfter == nil {
					m.openAfter = make(map[string]bool)
				}
				m.openAfter[item.file.Path] = true
			}
			if m.progress == nil {
				return m.startNext()
			}
		}
	}
	m.panelRow = max(0, min(m.panelRow, active+len(m.queue)+len(m.failed)-1))
	return nil
}
