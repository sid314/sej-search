package main

import (
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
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
