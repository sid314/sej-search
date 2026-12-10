package main

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type failedDownload struct {
	file file
	open bool
	err  error
}

func (m model) activeTransfer() string {
	received, expected := m.progress.Load(), m.progress.expected.Load()
	if expected <= 0 || received > expected {
		return fmt.Sprintf("%s %s read  %s", m.meter(-1, 7), size(received), clean(m.downloading))
	}
	fraction := float64(received) / float64(expected)
	return fmt.Sprintf("%s %3d%%  %s", m.meter(fraction, 7), int(100*fraction), clean(m.downloading))
}

func waitingTransfer(f file) string { return "┄┄┄┄┄┄┄ wait  " + clean(f.Name) }

func (m model) transferPanel(width, limit int, accent, muted lipgloss.Style) []string {
	clip := func(s string) string { return ansi.Truncate(s, width, "…") }
	jobCount := fmt.Sprintf("⇣ %d", 1+len(m.queue))
	if m.bytesPerSecond > 0 {
		jobCount = size(m.bytesPerSecond) + "/s  " + jobCount
	}
	title := accent.Render("DOWNLOADS") + strings.Repeat(" ", max(1, width-9-ansi.StringWidth(jobCount))) + muted.Render(jobCount)
	lines := []string{clip(title)}
	if limit >= 6 {
		bar, label := m.queueGauge(width)
		lines = append(lines, bar, clip(label))
	} else {
		bar, label := m.queueGauge(5)
		lines = append(lines, clip(bar+" "+label))
	}
	lines = append(lines, clip(m.activeTransfer()))
	show := min(len(m.queue), limit-len(lines))
	if show < len(m.queue) {
		show--
	} // leave a line for the overflow count
	for _, f := range m.queue[:show] {
		lines = append(lines, muted.Render(clip(waitingTransfer(f))))
	}
	if more := len(m.queue) - show; more > 0 {
		lines = append(lines, muted.Render(clip(fmt.Sprintf("+%d more · :queue", more))))
	}
	return lines
}

func (m model) queueView(accent, muted lipgloss.Style) string {
	var rows []string
	if m.progress != nil {
		rows = append(rows, m.activeTransfer())
	}
	for _, f := range m.queue {
		rows = append(rows, waitingTransfer(f))
	}
	for _, failure := range m.failed {
		rows = append(rows, "Failed   "+clean(failure.file.Name+"   "+failure.err.Error()))
	}
	actions := []shortcut{{"d", "remove"}}
	i := m.panelRow
	if m.progress != nil {
		i--
	}
	if i < 0 {
		actions[0].action = "cancel"
	} else if i >= len(m.queue) {
		actions = []shortcut{{"Enter/r", "retry"}, {"d", "remove"}}
	}
	return m.listView("  Download queue", rows, "Queue is empty.", actions, accent, muted)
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
	if moveRow(key, &m.panelRow, count, m.listCapacity()) || count == 0 {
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
		case "r", "enter":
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
