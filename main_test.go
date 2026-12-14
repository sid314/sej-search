package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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

func TestQueueProgressAcrossDownloads(t *testing.T) {
	m := model{ctx: context.Background(), width: 80, queue: []file{{Size: 100}, {Size: 300}}}
	m.startNext()
	m.progress.Store(40)
	check := func(want string) {
		t.Helper()
		if got := m.queueProgress(); !strings.Contains(got, want) {
			t.Fatalf("queue progress %q, want %q", got, want)
		}
	}
	check("10% · ~360 B left of 400 B")
	m.progress.Store(100)
	next, _ := m.Update(saved{path: "first"})
	m = next.(model)
	m.progress.Store(100)
	check("50% · ~200 B left of 400 B")
	m.queue = append(m.queue, file{Size: 100})
	check("40% · ~300 B left of 500 B")
	m.queue = append(m.queue, file{})
	check("300 B+ left (size unknown)")
	m.cancel()
}

func TestSettingsRoundTrip(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "sej-search", "config.json")
	cfg, err := loadConfig(path, home)
	if err != nil {
		t.Fatal(err)
	}
	m := model{cfg: cfg, configPath: path, input: textinput.New(), dir: cfg.DownloadDir}
	m.command("settings")
	if m.mode != settingsMode {
		t.Fatal(":settings did not open settings")
	}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	edit := func(row int, value string) {
		m.panelRow = row
		m.key(enter)
		m.input.SetValue(value)
		m.key(enter)
		if m.mode != settingsMode {
			t.Fatalf("could not save field: %s", m.status)
		}
	}
	dir := filepath.Join(home, "my downloads")
	edit(0, dir)
	edit(firstOpenerRow, "PDF = my viewer")
	edit(2, "6h")
	m.panelRow = 3
	m.key(enter)
	m.command("colorscheme latte")
	actual, err := loadConfig(path, home)
	if err != nil || actual.DownloadDir != dir || actual.Colorscheme != "latte" || actual.Programs[".pdf"] != "my viewer" || m.dir != dir || actual.CacheInterval != "6h" || actual.CourseFilenames {
		t.Fatalf("reloaded config: %+v, %v", actual, err)
	}
}

func TestSettingsLayout(t *testing.T) {
	m := model{height: 14, mode: settingsMode, cfg: config{DownloadDir: "/tmp/notes", Colorscheme: "everforest", CacheInterval: "24h", Programs: map[string]string{".pdf": "sioyek"}}}
	for _, width := range []int{48, 80} {
		m.width = width
		lines := strings.Split(ansi.Strip(m.View().Content), "\n")
		if len(lines) != m.height || !strings.Contains(lines[len(lines)-1], "‹Esc› back") || strings.Count(strings.Join(lines, "\n"), "everforest") != 1 {
			t.Fatalf("redundant settings layout at width %d: %q", width, lines)
		}
		column := -1
		for i, value := range []string{"/tmp/notes", "everforest", "24h", "off", "sioyek"} {
			before, _, found := strings.Cut(lines[2+i], value)
			at := ansi.StringWidth(before)
			if !found || (column >= 0 && at != column) {
				t.Fatalf("misaligned %q at width %d: %q", value, width, lines[2+i])
			}
			column = at
		}
	}
}

func TestBrowserFitsTerminal(t *testing.T) {
	f := file{Name: "週報.pdf", Path: strings.Repeat("lectures/", 20) + "週報.pdf"}
	f.Course.Title = strings.Repeat("Algorithms ", 12)
	m := model{files: []file{f}, cfg: config{Colorscheme: "mocha"}}
	m.filter("")
	for _, dims := range [][2]int{{32, 8}, {80, 24}, {104, 19}, {160, 42}} {
		m.width, m.height = dims[0], dims[1]
		content := ansi.Strip(m.View().Content)
		lines := strings.Split(content, "\n")
		if len(lines) != m.height || !strings.Contains(content, f.Name) || !strings.HasSuffix(lines[len(lines)-1], "NORMAL") {
			t.Fatalf("unexpected layout at %v: %q", dims, lines)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > m.width {
				t.Fatalf("line overflow at %v: %q", dims, line)
			}
		}
		if m.splitView() && !strings.Contains(content, " │ FILE DETAILS") {
			t.Fatalf("missing details pane at %v", dims)
		}
	}
}

func TestIndexCache(t *testing.T) {
	responses := make(chan string, 3)
	for _, data := range []string{`{"files":[{"name":"one"}]}`, `{"files":[{"name":"two"}]}`, `{`} {
		responses <- data
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.UserAgent(); got != "sej-search/1.0 (+https://github.com/sid314/sej-search)" {
			t.Errorf("unexpected User-Agent: %q", got)
		}
		select {
		case data := <-responses:
			fmt.Fprint(w, data)
		default:
			t.Error("unexpected request")
		}
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "cache", "files.json")
	check := func(force, wantErr bool, name string) {
		t.Helper()
		result := loadIndex(context.Background(), srv.URL, path, time.Hour, force)
		if (result.err != nil) != wantErr || len(search(result.files, name)) != 1 || result.files[0].Name != name {
			t.Fatalf("index: %+v", result)
		}
	}
	check(false, false, "one")
	check(false, false, "one")
	check(true, false, "two")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	check(false, true, "two")
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), `"two"`) {
		t.Fatalf("failed refresh damaged cache: %q, %v", data, err)
	}
}

func TestCourseFilenames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"colorscheme":"latte"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(path, dir)
	if err != nil || !cfg.CourseFilenames || cfg.CacheInterval != "24h" {
		t.Fatalf("legacy config defaults: %+v, %v", cfg, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "notes") }))
	defer srv.Close()
	f := file{Name: "notes.pdf", URL: srv.URL}
	f.Course.Codes, f.Course.Title = []string{"CS101"}, "Data/Structures"
	for i, want := range []string{"CS101-Data-Structures-notes.pdf", "CS101-Data-Structures-notes-1.pdf", "notes.pdf"} {
		got, err := download(context.Background(), f, dir, new(counter), i < 2, io.Discard)
		if err != nil || got != filepath.Join(dir, want) {
			t.Fatalf("download: %s, %v", got, err)
		}
	}
}

func TestPaletteCompletion(t *testing.T) {
	m := model{input: textinput.New()}
	m.key(tea.KeyPressMsg{Text: ":", Code: ':'})
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	back := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	m.key(tea.KeyPressMsg{Text: "c", Code: 'c'})
	m.key(tab)
	if got := m.input.Value(); got != "colorscheme " {
		t.Fatalf("command completion: %q", got)
	}
	m.key(tea.KeyPressMsg{Text: "m", Code: 'm'})
	for _, step := range []struct {
		key  tea.KeyPressMsg
		want string
	}{{tab, "macchiato"}, {tab, "mocha"}, {back, "macchiato"}} {
		m.key(step.key)
		if got := m.input.Value(); got != "colorscheme "+step.want {
			t.Fatalf("theme completion: %q", got)
		}
	}
	m.key(tea.KeyPressMsg{Code: tea.KeyEsc})
	m.key(tea.KeyPressMsg{Text: ":", Code: ':'})
	m.key(tab)
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.mode != settingsMode {
		t.Fatal("completed settings command did not execute")
	}
}

func TestShiftEnterOpensActiveDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.PDF")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	// A missing executable makes the opener observable without launching a viewer.
	m := model{files: []file{{Path: "notes"}}, progress: new(counter), activePath: "notes",
		cfg: config{Programs: map[string]string{".pdf": filepath.Join(t.TempDir(), "viewer")}}}
	_, m.cancel = context.WithCancel(context.Background())
	m.filter("")
	m.key(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})
	if !m.openAfter["notes"] || len(m.queue) != 0 {
		t.Fatal("Shift+Enter should open the active download without requeueing it")
	}
	_, cmd := m.Update(saved{path: path})
	if cmd == nil {
		t.Fatal("completed download was not opened")
	}
	if _, ok := cmd().(openError); !ok {
		t.Fatal("expected configured viewer failure")
	}
}

func TestPersistentDownloadVerification(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "notes") }))
	defer srv.Close()
	history, dir := t.TempDir(), t.TempDir()
	f := file{Path: "course/notes", URL: srv.URL, Name: "notes.pdf"}
	get := func() saved {
		t.Helper()
		result := ensureDownload(context.Background(), f, dir, history, new(counter), false)
		if result.err != nil || result.historyErr != nil {
			t.Fatalf("download: %+v", result)
		}
		return result
	}
	first := get()
	dir = t.TempDir()
	f.URL = "invalid" // A verified local hit must not contact the archive.
	if hit := get(); !hit.reused || hit.path != first.path {
		t.Fatalf("expected verified local file: %+v", hit)
	}
	f.URL = srv.URL
	if err := os.WriteFile(first.path, []byte("edits"), 0600); err != nil {
		t.Fatal(err)
	}
	second := get()
	if second.reused || filepath.Dir(second.path) != dir {
		t.Fatalf("same-size edit was not detected: %+v", second)
	}
	if err := os.Remove(second.path); err != nil {
		t.Fatal(err)
	}
	if result := get(); result.reused {
		t.Fatal("missing local file reported as present")
	}
}
