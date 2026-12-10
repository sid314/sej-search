package main

import (
	"fmt"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

func TestSharedListNavigation(t *testing.T) {
	for _, screen := range []mode{normal, visual, settingsMode, downloadsMode, bookmarksMode, queueMode} {
		m := model{mode: screen, height: 8, width: 60, input: textinput.New(), history: map[string]downloadRecord{},
			cfg: config{Bookmarks: map[string]string{}, Programs: map[string]string{}}}
		for i := 0; i < 20; i++ {
			key := fmt.Sprint(i)
			f := file{Path: key}
			m.files = append(m.files, f)
			m.queue = append(m.queue, f)
			m.cfg.Programs[key] = key
			m.cfg.Bookmarks[key] = key
			m.history[key] = downloadRecord{ArchivePath: key}
		}
		m.filter("")
		row := &m.panelRow
		page := m.listCapacity()
		if screen == normal || screen == visual {
			row = &m.selected
			page = m.rows()
		}
		press := func(code rune) { m.key(tea.KeyPressMsg{Code: code}) }
		press(tea.KeyPgDown)
		if *row != page {
			t.Fatalf("screen %d: page down moved to %d, want %d", screen, *row, page)
		}
		press('G')
		end := *row
		press('g')
		if *row != end {
			t.Fatal("single g moved the cursor")
		}
		press('g')
		if *row != 0 {
			t.Fatalf("screen %d: gg did not jump to first", screen)
		}
		press(tea.KeyDown)
		press(':')
		if m.mode != commandMode {
			t.Fatalf("screen %d: command palette unreachable", screen)
		}
		press(tea.KeyEsc)
		if m.mode != screen || *row != 1 {
			t.Fatalf("screen %d: cancelling palette lost the selection", screen)
		}
		press('?')
		press(tea.KeyEnd)
		press(tea.KeyEsc)
		if m.helpVisible || *row != 1 || m.mode != screen {
			t.Fatalf("screen %d: help lost the selection", screen)
		}
	}
}
