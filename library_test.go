package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

func TestLocateOfflineDownload(t *testing.T) {
	dir := t.TempDir()
	r := downloadRecord{"archive/notes.pdf", filepath.Join(dir, "missing.pdf"), fmt.Sprintf("%x", sha256.Sum256([]byte("notes")))}
	m := model{ctx: context.Background(), configPath: filepath.Join(dir, "config.json"), input: textinput.New(), history: map[string]downloadRecord{r.ArchivePath: r}}
	m.command("downloads")
	m.key(tea.KeyPressMsg{Code: 'l', Text: "l"})
	path := filepath.Join(dir, "moved.pdf")
	if err := os.WriteFile(path, []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	m.input.SetValue(path)
	result := m.key(tea.KeyPressMsg{Code: tea.KeyEnter})()
	next, _ := m.Update(result)
	records := next.(model).loadHistory().(historyLoaded)
	if records[r.ArchivePath].LocalPath != path {
		t.Fatalf("missing relinked record: %v", records)
	}
}
