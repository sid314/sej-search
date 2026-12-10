package main

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type guideSection struct {
	title string
	keys  []shortcut
}

var guide = []guideSection{
	{"󰉋  Browse", []shortcut{
		{"j / k", "Move down or up (also ↓ / ↑)"},
		{"gg / G", "Jump to the first or last file"},
		{"PgUp / PgDn", "Move one page"},
		{"v", "Select a range; Esc cancels"},
		{"Enter", "Download or reuse a verified copy"},
		{"o / Shift+Enter", "Open the selected files"},
	}},
	{"  Search", []shortcut{
		{"/", "Start a search; Enter applies, Esc restores"},
		{"course:", "Match a course code"},
		{"section:", "Match a section or its prefix"},
		{"sem: / ext:", "Filter by semester or file extension"},
		{"Tab / Shift+Tab", "Cycle filter names and values"},
		{"Ctrl+S", "Give the exact search a bookmark name"},
	}},
	{"  Your library", []shortcut{
		{"↓", "Previously downloaded; checked again on use"},
		{":downloads", "Open with o; clear missing entries with d"},
		{":queue", "Cancel or remove with d; retry with r"},
		{":bookmarks", "Apply with Enter; remove with d"},
	}},
	{"  Commands", []shortcut{
		{":", "Open the palette; Tab completes"},
		{":settings", "Edit paths, filenames, refresh and openers"},
		{":colorscheme", "Choose a theme; Tab lists matches"},
		{":update", "Refresh the archive index now"},
		{"? / F1", "Show shortcuts; use F1 while typing"},
		{":q", "Quit"},
	}},
}

func (m *model) showHelp() {
	m.helpVisible, m.helpOffset = true, 0
}

func (m model) helpLines() []string {
	width := max(1, m.width)
	cols := 1
	if width >= 92 {
		cols = 2
	}
	cardWidth := (width - 2*(cols-1)) / cols
	p := palettes[m.cfg.Colorscheme]
	keyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.highlight)).Bold(true)
	titleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(p.accent)).Bold(true)
	frame := lipgloss.NewStyle().Foreground(lipgloss.Color(p.muted))
	var lines []string
	for i := 0; i < len(guide); i += cols {
		cards := make([]string, min(cols, len(guide)-i))
		for j := range cards {
			cards[j] = guide[i+j].render(cardWidth, keyStyle, titleStyle, frame)
		}
		block := cards[0]
		if len(cards) == 2 {
			block = lipgloss.JoinHorizontal(lipgloss.Top, cards[0], "  ", cards[1])
		}
		lines = append(lines, strings.Split(block, "\n")...)
	}
	lines = append(lines, "")
	example := "Try a search   course:CH2012 sem:3 ext:pdf midsem"
	for _, line := range strings.Split(ansi.Wrap(example, width, ""), "\n") {
		lines = append(lines, keyStyle.Render(line))
	}
	return lines
}

func (g guideSection) render(width int, keyStyle, titleStyle, frame lipgloss.Style) string {
	// Leave room for the border and one cell of padding on either side.
	inner := max(1, width-4)
	stack := inner < 29
	var lines []string
	keyWidth := 0
	for _, k := range g.keys {
		keyWidth = max(keyWidth, ansi.StringWidth(k.key))
	}
	for _, k := range g.keys {
		prefix := keyStyle.Render(k.key)
		descWidth := inner
		if stack {
			lines = append(lines, ansi.Truncate(prefix, inner, "…"))
		} else {
			prefix += strings.Repeat(" ", keyWidth-ansi.StringWidth(k.key)+2)
			descWidth -= keyWidth + 2
		}
		for i, line := range strings.Split(ansi.Wrap(k.action, descWidth, ""), "\n") {
			if !stack {
				if i == 0 {
					line = prefix + line
				} else {
					line = strings.Repeat(" ", keyWidth+2) + line
				}
			}
			lines = append(lines, line)
		}
	}
	title := titleStyle.Render(g.title)
	if width < 8 {
		return strings.Join(append([]string{ansi.Truncate(title, width, "")}, lines...), "\n")
	}
	body := strings.Join(append([]string{title, ""}, lines...), "\n")
	return lipgloss.NewStyle().Width(width).Border(lipgloss.RoundedBorder()).BorderForeground(frame.GetForeground()).Padding(0, 1).Render(body)
}

func (m *model) helpKey(key string) {
	page := max(1, m.height-2)
	switch key {
	case "?", "esc", "f1":
		m.helpVisible = false
	case "j", "down":
		m.helpOffset++
	case "k", "up":
		m.helpOffset--
	case "pgdown":
		m.helpOffset += page
	case "pgup":
		m.helpOffset -= page
	case "home", "g":
		m.helpOffset = 0
	case "end", "G":
		m.helpOffset = len(m.helpLines())
	}
	m.helpOffset = max(0, min(m.helpOffset, len(m.helpLines())-page))
}

func (m model) helpView(accent, muted lipgloss.Style) string {
	lines := m.helpLines()
	page := max(1, m.height-2)
	start := max(0, min(m.helpOffset, len(lines)-page))
	return m.withFooter(append([]string{m.header("  Keyboard guide", "Sadaqah-E-Jariyah", accent, muted)}, lines[start:min(len(lines), start+page)]...), "HELP", []shortcut{{"Esc", "back"}, {"j/k", "scroll"}, {"PgDn", "page"}}, accent, muted)
}
