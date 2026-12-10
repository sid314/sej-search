package main

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var shortcuts = []string{
	"Browser",
	"j / k, arrows    Move down / up",
	"gg / G           First / last result",
	"PgUp / PgDown    Move one page",
	"v                Select a range; Esc cancels",
	"Enter            Download or reuse verified copy",
	"Shift+Enter / o  Open; ↓ means previously downloaded",
	"/                Search; Enter applies, Esc restores",
	":                Command palette; Tab cycles matches",
	"? / F1           Shortcuts (use F1 while typing)",
	"",
	"Search",
	"Combine free text with course:, section:, sem: and ext:",
	"Example: course:CH2012 sem:3 ext:pdf midsem",
	"Tab / Shift+Tab  Complete the last filter or value",
	"",
	"Commands",
	":downloads       o opens the file; d clears all missing entries",
	":queue           d cancel/remove; r retry failed download",
	"Ctrl+S           Name and save the exact search string",
	":bookmarks       Enter applies a bookmark; d removes it",
	":settings        Edit directory, naming, refresh and openers",
	":colorscheme     Follow with a theme name; Tab completes",
	":update          Refresh the archive index now",
	":q               Quit",
}

func (m *model) showHelp() {
	m.helpVisible, m.helpOffset = true, 0
}

func (m model) helpLines() []string {
	return strings.Split(ansi.Wrap(strings.Join(shortcuts, "\n"), max(1, m.width), ""), "\n")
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
	return m.withFooter(append([]string{m.header("  Shortcuts", "", accent, muted)}, lines[start:min(len(lines), start+page)]...), "HELP", []shortcut{{"Esc", "back"}, {"j/k", "scroll"}, {"PgDn", "page"}}, accent, muted)
}
