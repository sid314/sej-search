package main

import (
	"path/filepath"
	"testing"
)

func TestBookmarkCourseAndQuery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg, err := loadConfig(path, dir)
	if err != nil {
		t.Fatal(err)
	}
	f := file{Name: "notes.pdf"}
	f.Course.Codes = []string{"CH2012"}
	m := model{configPath: path, cfg: cfg, files: []file{f}}
	m.filter("")
	m.command("bookmark")
	m.query = "ext:pdf"
	m.command("bookmark Documents")
	cfg, err = loadConfig(path, dir)
	if err != nil || cfg.Bookmarks["course:CH2012"] != "course:CH2012" || cfg.Bookmarks["Documents"] != "ext:pdf" {
		t.Fatalf("%v %v", cfg.Bookmarks, err)
	}
	m.query = ""
	m.command("bookmarks")
	m.bookmarksKey("enter")
	if m.query != "ext:pdf" || len(m.results) != 1 {
		t.Fatal("query not applied")
	}
}
