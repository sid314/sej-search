package main

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestHelpPreservesSearch(t *testing.T) {
	m := model{mode: searchMode, input: textinput.New(), width: 32, height: 8}
	m.input.Focus()
	m.key(tea.KeyPressMsg{Code: '?', Text: "?"})
	m.key(tea.KeyPressMsg{Code: tea.KeyF1})
	if !m.helpVisible || m.input.Value() != "?" {
		t.Fatal("F1 should overlay the literal search")
	}
	m.helpKey("pgdown")
	if m.helpOffset == 0 {
		t.Fatal("help did not scroll")
	}
	m.helpKey("esc")
	if m.helpVisible || m.mode != searchMode || m.input.Value() != "?" {
		t.Fatal("search was not restored")
	}
}

func TestHelpCardsFitTerminal(t *testing.T) {
	for _, width := range []int{24, 48, 91, 92, 140} {
		m := model{width: width, height: 16, cfg: config{Colorscheme: "dracula"}}
		grid := false
		for _, line := range m.helpLines() {
			if ansi.StringWidth(line) > width {
				t.Fatalf("overflow at %d: %q", width, line)
			}
			if strings.Contains(line, "Browse") && strings.Contains(line, "Search") {
				grid = true
			}
		}
		if grid != (width >= 92) {
			t.Fatalf("unexpected layout at %d", width)
		}
		m.helpKey("G")
		if !strings.Contains(ansi.Strip(m.helpView(lipgloss.NewStyle(), lipgloss.NewStyle())), "midsem") {
			t.Fatalf("example unreachable at %d", width)
		}
	}
}
