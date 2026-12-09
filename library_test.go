package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestRemoveMissingDownloads(t *testing.T) {
	dir := t.TempDir()
	m := model{configPath: filepath.Join(dir, "config.json")}
	for _, name := range []string{"missing.pdf", "modified.pdf"} {
		r := downloadRecord{ArchivePath: name, LocalPath: filepath.Join(dir, name)}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeAtomic(filepath.Join(m.historyDir(), recordName(name)), data); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "modified.pdf"), []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	m.history = m.loadHistory().(historyLoaded)
	m.command("downloads")
	m.panelRow = 1
	m.key(tea.KeyPressMsg{Code: 'd', Text: "d"})
	records := m.loadHistory().(historyLoaded)
	if len(records) != 1 || records["modified.pdf"].LocalPath == "" || len(m.history) != 1 || m.panelRow != 0 {
		t.Fatalf("unexpected remaining records: %v", records)
	}
}
