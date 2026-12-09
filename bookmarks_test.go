package main

import (
	"path/filepath"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

func TestNamedBookmarkKeepsExactSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg, err := loadConfig(path, dir)
	if err != nil {
		t.Fatal(err)
	}
	f := file{Name: "notes.pdf"}
	f.Course.Codes = []string{"CH2012"}
	m := model{configPath: path, cfg: cfg, files: []file{f}, input: textinput.New()}
	m.filter("")
	save := tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	m.key(save)
	if m.bookmarkName != nil {
		t.Fatal("empty query used the selected course")
	}
	m.mode = searchMode
	const query = "  Ext:PDF   course:CH2012 "
	m.input.SetValue(query)
	m.key(save)
	m.bookmarkName.SetValue("Documents")
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	cfg, err = loadConfig(path, dir)
	if err != nil || len(cfg.Bookmarks) != 1 || cfg.Bookmarks["Documents"] != query || m.input.Value() != query {
		t.Fatalf("%v %v", cfg.Bookmarks, err)
	}
	m.query = ""
	m.command("bookmarks")
	m.bookmarksKey("enter")
	if m.query != query || len(m.results) != 1 {
		t.Fatal("query not applied")
	}
}
