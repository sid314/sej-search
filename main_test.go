package main

import (
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

func TestModalKeys(t *testing.T) {
	m := model{input: textinput.New(), files: []file{
		{Path: "a", fields: []string{"java"}},
		{Path: "b", fields: []string{"kernel"}},
		{Path: "c", fields: []string{"logic"}},
	}}
	m.filter("")
	press := func(key tea.KeyPressMsg) tea.Cmd {
		next, cmd := m.Update(key)
		m = next.(model)
		return cmd
	}
	typeKeys := func(s string) {
		for _, r := range s {
			press(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	typeKeys("Gvgg")
	if first, last := m.selection(); m.mode != visual || first != 0 || last != 2 || m.selected != 0 {
		t.Fatalf("reverse visual selection: %d..%d, cursor %d, mode %d", first, last, m.selected, m.mode)
	}
	m.progress, m.activePath = new(counter), "b"
	press(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.mode != normal || len(m.queue) != 2 || m.queue[0].Path != "a" || m.queue[1].Path != "c" {
		t.Fatalf("visual download queue: %v", m.queue)
	}
	typeKeys("j/j")
	if len(m.results) != 1 || m.results[0] != 0 {
		t.Fatal("j in search should filter rather than navigate")
	}
	press(tea.KeyPressMsg{Code: tea.KeyEsc})
	if len(m.results) != 3 || m.selected != 1 || m.mode != normal {
		t.Fatal("cancelled search did not restore the list and cursor")
	}
	typeKeys("/k")
	press(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.query != "k" || m.mode != normal || len(m.results) != 1 {
		t.Fatal("accepted search did not preserve the filter")
	}
	m.progress = nil
	typeKeys(":q")
	cmd := press(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal(":q returned no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal(":q did not quit")
	}
}
