package main

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type downloadRecord struct {
	ArchivePath string `json:"archive_path"`
	LocalPath   string `json:"local_path"`
	SHA256      string `json:"sha256"`
}

type historyLoaded map[string]downloadRecord

func (m model) historyDir() string { return filepath.Join(filepath.Dir(m.configPath), "downloads") }

func recordName(path string) string { return fmt.Sprintf("%x.json", sha256.Sum256([]byte(path))) }

func (m model) loadHistory() tea.Msg {
	records := historyLoaded{}
	dir := m.historyDir()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return openError{fmt.Errorf("download history: %w", err)}
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		var r downloadRecord
		if err == nil && json.Unmarshal(data, &r) == nil && entry.Name() == recordName(r.ArchivePath) && filepath.IsAbs(r.LocalPath) {
			records[r.ArchivePath] = r
		}
	}
	return records
}

func (r downloadRecord) verified(ctx context.Context) bool {
	if !filepath.IsAbs(r.LocalPath) || len(r.SHA256) != sha256.Size*2 {
		return false
	}
	info, err := os.Lstat(r.LocalPath)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(r.LocalPath)
	if err != nil {
		return false
	}
	defer f.Close()
	hash := sha256.New()
	buf := make([]byte, 64*1024)
	for ctx.Err() == nil {
		n, err := f.Read(buf)
		hash.Write(buf[:n])
		if err == io.EOF {
			return hex.EncodeToString(hash.Sum(nil)) == r.SHA256
		}
		if err != nil {
			break
		}
	}
	return false
}

func ensureDownload(ctx context.Context, f file, dir, historyDir string, p *counter, courseFilenames bool) saved {
	// A separate atomic record per archive path avoids losing unrelated entries
	// when two instances download different files at the same time.
	key := recordName(f.Path)
	recordPath := filepath.Join(historyDir, key)
	var record downloadRecord
	if data, err := os.ReadFile(recordPath); err == nil && json.Unmarshal(data, &record) == nil &&
		record.ArchivePath == f.Path && record.verified(ctx) {
		return saved{path: record.LocalPath, reused: true, record: record}
	}
	if err := ctx.Err(); err != nil {
		return saved{err: err}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return saved{err: err}
	}
	hash := sha256.New()
	path, err := download(ctx, f, dir, p, courseFilenames, hash)
	if err != nil {
		return saved{err: err}
	}
	record = downloadRecord{ArchivePath: f.Path, LocalPath: path, SHA256: hex.EncodeToString(hash.Sum(nil))}
	data, err := json.Marshal(record)
	if err == nil {
		err = writeAtomic(recordPath, data)
	}
	return saved{path: path, historyErr: err, record: record}
}
