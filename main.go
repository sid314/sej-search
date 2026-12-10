package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type catalog struct {
	files   []file
	err     error
	checked time.Time
}
type indexDue time.Time
type saved struct {
	path       string
	err        error
	historyErr error
	reused     bool
	record     downloadRecord
}
type tick struct{ progress *counter }

type mode int

const (
	normal mode = iota
	visual
	searchMode
	commandMode
	settingsMode
	settingEdit
	downloadsMode
	queueMode
	bookmarksMode
)

func pulse(p *counter) tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return tick{p} })
}

type model struct {
	ctx                     context.Context
	input                   textinput.Model
	bookmarkName            *textinput.Model
	mode                    mode
	commandFrom             mode
	query                   string
	anchor, beforeSearch    int
	pendingG                bool
	dir                     string
	cfg                     config
	configPath              string
	cachePath               string
	loadingIndex            bool
	indexChecked, nextIndex time.Time
	panelRow                int
	helpVisible             bool
	helpOffset              int
	completions             []string
	openAfter               map[string]bool
	history                 map[string]downloadRecord
	files                   []file
	results                 []int
	selected, width, height int
	loadErr                 error
	status, downloading     string
	activePath              string
	activeFile              file
	failed                  []failedDownload
	queue                   []file
	progress                *counter
	transferFrame           int
	rateSince               time.Time
	rateBytes               int64
	bytesPerSecond          int64
	completedBytes          int64
	cancel                  context.CancelFunc
	quitting                bool
}

func (m model) fetch(force bool) tea.Cmd {
	ttl, _ := time.ParseDuration(m.cfg.CacheInterval)
	return func() tea.Msg { return loadIndex(m.ctx, catalogURL, m.cachePath, ttl, force) }
}
func (m model) Init() tea.Cmd { return tea.Batch(m.fetch(false), m.loadHistory, textinput.Blink) }

func (m model) underlyingMode() mode {
	if m.mode == commandMode {
		return m.commandFrom
	}
	return m.mode
}

func (m *model) refreshIndex() tea.Cmd {
	if m.loadingIndex {
		return nil
	}
	m.loadingIndex = true
	m.status = "Updating archive index…"
	return m.fetch(true)
}

func (m *model) scheduleIndex() tea.Cmd {
	ttl, _ := time.ParseDuration(m.cfg.CacheInterval)
	due := m.indexChecked.Add(ttl)
	m.nextIndex = due
	return tea.Tick(time.Until(due), func(time.Time) tea.Msg { return indexDue(due) })
}
func (m model) rows() int {
	reserved := 4 // masthead, prompt, result count, mode line
	if (m.progress != nil && !m.sidebarTransfers()) || m.status != "" {
		reserved++
	}
	if m.height >= 12 && !m.splitView() {
		reserved += 7 // details heading and up to six metadata rows
	}
	return max(1, m.height-reserved)
}
func (m *model) filter(query string) { m.results = search(m.files, query); m.selected = 0 }

func (m model) selection() (int, int) {
	if m.mode == visual {
		return min(m.anchor, m.selected), max(m.anchor, m.selected)
	}
	return m.selected, m.selected
}

func (m *model) enqueue(open bool) tea.Cmd {
	seen := make(map[string]bool, len(m.queue)+1)
	if m.progress != nil {
		seen[m.activePath] = true
	}
	for _, f := range m.queue {
		seen[f.Path] = true
	}
	first, last := m.selection()
	for _, id := range m.results[first : last+1] {
		f := m.files[id]
		if open {
			if m.openAfter == nil {
				m.openAfter = make(map[string]bool)
			}
			m.openAfter[f.Path] = true
		}
		if !seen[f.Path] {
			m.failed = slices.DeleteFunc(m.failed, func(d failedDownload) bool { return d.file.Path == f.Path })
			m.queue = append(m.queue, f)
			seen[f.Path] = true
		}
	}
	m.mode = normal
	if m.progress == nil && len(m.queue) > 0 {
		return m.startNext()
	}
	return nil
}

func (m *model) startNext() tea.Cmd {
	f := m.queue[0]
	m.queue = m.queue[1:]
	ctx, cancel := context.WithCancel(m.ctx)
	p := new(counter)
	if f.Size > 0 {
		p.expected.Store(f.Size)
	} else {
		p.expected.Store(-1)
	}
	m.progress, m.cancel, m.downloading, m.activePath = p, cancel, f.Name, f.Path
	m.activeFile = f
	m.transferFrame = 0
	m.rateSince, m.rateBytes, m.bytesPerSecond = time.Now(), 0, 0
	dir, courseFilenames := m.dir, m.cfg.CourseFilenames
	historyDir := m.historyDir()
	return tea.Batch(pulse(p), func() tea.Msg {
		return ensureDownload(ctx, f, dir, historyDir, p, courseFilenames)
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case libraryNotice:
		m.status = string(v)
	case historyLoaded:
		for path, r := range m.history {
			v[path] = r
		}
		m.history = v
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		m.input.SetWidth(max(1, v.Width-5))
		if m.bookmarkName != nil {
			m.bookmarkName.SetWidth(max(1, v.Width-18))
		}
	case indexDue:
		if m.nextIndex.Equal(time.Time(v)) && !m.loadingIndex {
			m.loadingIndex = true
			return m, m.fetch(false)
		}
	case catalog:
		m.loadingIndex, m.indexChecked = false, v.checked
		if v.files != nil {
			var selected, anchor string
			if len(m.results) > 0 {
				selected = m.files[m.results[m.selected]].Path
				if m.underlyingMode() == visual {
					anchor = m.files[m.results[m.anchor]].Path
				}
			}
			m.files = v.files
			query := m.query
			if m.mode == searchMode {
				query = m.input.Value()
			}
			m.filter(query)
			m.anchor = 0
			for i, id := range m.results {
				if m.files[id].Path == selected {
					m.selected = i
				}
				if m.files[id].Path == anchor {
					m.anchor = i
				}
			}
			if m.underlyingMode() == visual && len(m.results) == 0 {
				if m.mode == commandMode {
					m.commandFrom = normal
				} else {
					m.mode = normal
				}
			}
		}
		m.loadErr = nil
		if v.err != nil {
			if m.files == nil {
				m.loadErr = v.err
			}
			m.status = "Index update: " + v.err.Error()
		} else if m.status == "Updating archive index…" || strings.HasPrefix(m.status, "Index update: ") {
			m.status = "Archive index updated"
		}
		cmd := m.scheduleIndex()
		return m, cmd
	case saved:
		m.cancel()
		if v.err == nil {
			m.completedBytes += m.progress.Load()
		}
		m.progress = nil
		if m.quitting {
			return m, tea.Quit
		}
		var open tea.Cmd
		if v.err != nil {
			m.status = "Download failed: " + v.err.Error()
			m.failed = append(m.failed, failedDownload{m.activeFile, m.openAfter[m.activePath], v.err})
		} else {
			m.status = "Saved " + v.path
			if v.historyErr == nil && v.record.LocalPath != "" {
				if m.history == nil {
					m.history = make(map[string]downloadRecord)
				}
				m.history[v.record.ArchivePath] = v.record
			}
			if v.reused {
				m.status = "Already downloaded: " + v.path
			} else if v.historyErr != nil {
				m.status += " (history not saved: " + v.historyErr.Error() + ")"
			}
			if m.openAfter[m.activePath] {
				open = openFile(v.path, m.cfg)
			}
		}
		delete(m.openAfter, m.activePath)
		if m.underlyingMode() == queueMode && m.panelRow > 0 {
			m.panelRow--
		}
		if len(m.queue) > 0 {
			cmd := m.startNext()
			return m, tea.Batch(open, cmd)
		}
		m.completedBytes = 0
		return m, open
	case openError:
		m.status = "Open failed: " + v.err.Error()
	case tick:
		if m.progress == v.progress && m.progress != nil {
			m.transferFrame++
			if elapsed := time.Since(m.rateSince); elapsed >= time.Second {
				received := m.progress.Load()
				m.bytesPerSecond = int64(float64(received-m.rateBytes) / elapsed.Seconds())
				m.rateSince, m.rateBytes = time.Now(), received
			}
			return m, pulse(m.progress)
		}
	case tea.KeyPressMsg:
		cmd := m.key(v)
		return m, cmd
	}
	if m.bookmarkName != nil {
		var cmd tea.Cmd
		*m.bookmarkName, cmd = m.bookmarkName.Update(msg)
		return m, cmd
	}
	if m.mode == searchMode || m.mode == commandMode || m.mode == settingEdit {
		cmd := m.edit(msg)
		return m, cmd
	}
	return m, nil
}

func (m *model) edit(msg tea.Msg) tea.Cmd {
	old := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if old != m.input.Value() {
		m.completions = nil
	}
	if m.mode == searchMode && m.input.Value() != old {
		m.filter(m.input.Value())
	}
	return cmd
}

func (m *model) quit() tea.Cmd {
	if m.progress == nil {
		return tea.Quit
	}
	m.quitting = true
	m.cancel()
	return nil
}

func (m *model) key(v tea.KeyPressMsg) tea.Cmd {
	key := v.String()
	if v.Text != "" {
		key = v.Text
	}
	if m.quitting {
		return nil
	}
	if key == "ctrl+c" {
		return m.quit()
	}
	typing := m.bookmarkName != nil || m.mode == searchMode || m.mode == commandMode || m.mode == settingEdit
	if m.helpVisible || !typing {
		if key == "g" {
			m.pendingG = !m.pendingG
			if m.pendingG {
				return nil
			}
			key = "home"
		} else {
			m.pendingG = false
		}
	}
	if m.helpVisible {
		m.helpKey(key)
		return nil
	}
	if key == "f1" || key == "?" && !typing {
		m.showHelp()
		return nil
	}
	if key == ":" && !typing {
		m.commandFrom = m.mode
		m.mode = commandMode
		m.input.Prompt = ": "
		m.input.Placeholder = "command"
		m.input.SetValue("")
		m.completions = nil
		return m.input.Focus()
	}
	if m.bookmarkName != nil {
		switch key {
		case "esc":
			m.bookmarkName = nil
			m.status = ""
		case "enter":
			m.saveBookmark()
		default:
			var cmd tea.Cmd
			*m.bookmarkName, cmd = m.bookmarkName.Update(v)
			return cmd
		}
		return nil
	}
	if (m.mode == searchMode || m.mode == normal) && key == "ctrl+s" {
		return m.promptBookmark()
	}
	if m.mode == downloadsMode {
		return m.downloadsKey(key)
	}
	if m.mode == queueMode {
		return m.queueKey(key)
	}
	if m.mode == bookmarksMode {
		m.bookmarksKey(key)
		return nil
	}
	if m.mode == settingsMode || m.mode == settingEdit {
		return m.settingsKey(v, key)
	}
	if m.mode == searchMode || m.mode == commandMode {
		if key == "tab" || key == "shift+tab" {
			m.completeInput(key == "shift+tab")
			return nil
		}
		m.completions = nil
		if key != "enter" && key != "esc" {
			return m.edit(v)
		}
		editing := m.mode
		m.mode = normal
		m.input.Blur()
		value := m.input.Value()
		if editing == searchMode {
			if key == "enter" {
				m.query = value
			} else {
				m.filter(m.query)
				m.selected = max(0, min(m.beforeSearch, len(m.results)-1))
			}
		} else {
			m.mode = m.commandFrom
			if key == "enter" {
				return m.command(value)
			}
		}
		return nil
	}
	if moveRow(key, &m.selected, len(m.results), m.rows()) {
		return nil
	}
	switch key {
	case "esc":
		m.mode = normal
	case "v":
		if m.mode == visual {
			m.mode = normal
		} else if len(m.results) > 0 {
			m.mode, m.anchor = visual, m.selected
		}
	case "/":
		m.input.Prompt = "  "
		m.input.Placeholder = "search files or courses"
		m.mode, m.beforeSearch = searchMode, m.selected
		m.input.SetValue(m.query)
		m.input.CursorEnd()
		return m.input.Focus()
	case "enter", "shift+enter", "o":
		if len(m.results) > 0 {
			return m.enqueue(key != "enter")
		}
	case "ctrl+r":
		if m.loadErr != nil {
			return m.refreshIndex()
		}
	}
	return nil
}

func size(n int64) string {
	for _, u := range []struct {
		n      int64
		suffix string
	}{{1 << 30, "GiB"}, {1 << 20, "MiB"}, {1 << 10, "KiB"}} {
		if n >= u.n {
			return fmt.Sprintf("%.1f %s", float64(n)/float64(u.n), u.suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func (m model) queueGauge(width int) (bar, label string) {
	received := m.progress.Load()
	expected := m.progress.expected.Load()
	left := max(0, expected-received)
	unknown := expected < 0 || received > expected
	for _, f := range m.queue {
		if f.Size <= 0 {
			unknown = true
		} else {
			left += f.Size
		}
	}
	done := m.completedBytes + received
	if unknown {
		return m.meter(-1, width), fmt.Sprintf("%s+ left (size unknown)", size(left))
	}
	total := done + left
	fraction := float64(done) / float64(max(1, total))
	return m.meter(fraction, width), fmt.Sprintf("%d%% · ~%s left of %s", int(100*fraction), size(left), size(total))
}

func (m model) queueProgress() string {
	bar, label := m.queueGauge(max(3, min(20, m.width/5)))
	return fmt.Sprintf("%s %s · %d queued · %s", bar, label, len(m.queue), clean(m.downloading))
}

func (m model) View() tea.View {
	p := palettes[m.cfg.Colorscheme]
	view := tea.NewView("")
	view.AltScreen = true
	view.ForegroundColor = lipgloss.Color(p.text)
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color(p.accent)).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color(p.muted))
	clip := func(s string) string { return ansi.Truncate(clean(s), max(1, m.width), "…") }
	if m.helpVisible {
		view.SetContent(m.helpView(accent, muted))
		return view
	}
	if m.mode == commandMode {
		lines := []string{m.header("  Commands", "", accent, muted), "", ansi.Truncate("  "+m.input.View(), max(1, m.width), "…")}
		choices := m.completions
		if len(choices) == 0 {
			choices = commandMatches(m.input.Value())
		}
		page := max(1, m.height-len(lines)-1)
		selected := slices.Index(choices, m.input.Value())
		start := max(0, selected) / page * page
		for i := start; i < min(start+page, len(choices)); i++ {
			lines = append(lines, ansi.Truncate(selectionLine(choices[i], i == selected, accent), max(1, m.width), "…"))
		}
		view.SetContent(m.withFooter(lines, "", []shortcut{{"Enter", "run"}, {"Esc", "back"}, {"Tab", "complete"}, {"Shift+Tab", "previous"}, {"F1", "help"}}, accent, muted))
		return view
	}
	if m.mode == bookmarksMode {
		view.SetContent(m.bookmarksView(accent, muted))
		return view
	}
	if m.mode == queueMode {
		view.SetContent(m.queueView(accent, muted))
		return view
	}
	if m.mode == downloadsMode {
		view.SetContent(m.downloadsView(accent, muted))
		return view
	}
	if m.mode == settingsMode || m.mode == settingEdit {
		view.SetContent(m.settingsView(accent, muted))
		return view
	}
	count := fmt.Sprintf("%d files", len(m.files))
	if len(m.results) != len(m.files) {
		count = fmt.Sprintf("%d of %d files", len(m.results), len(m.files))
	}
	lines := []string{m.header("󰉋  Sadaqah-E-Jariyah", count, accent, muted)}
	label := ""
	switch {
	case m.loadErr != nil:
		label = "Index failed: " + m.loadErr.Error()
	case m.files == nil:
		label = "Loading archive index…"
	case len(m.results) == 0:
		label = "No matches. Try a shorter name or course code."
	}
	if m.mode == searchMode {
		lines = append(lines, ansi.Truncate("  "+m.input.View(), max(1, m.width), "…"))
	} else if m.query == "" {
		lines = append(lines, muted.Render(clip("    / to search")))
	} else {
		lines = append(lines, clip("    "+m.query))
	}
	if label == "" && m.fileListWidth() >= 56 && m.height >= 12 {
		label = "     Filename"
		label += strings.Repeat(" ", m.fileListWidth()*2/3+2-len(label)) + "Course"
	}
	lines = append(lines, muted.Render(clip(label)))
	lines = append(lines, m.browserRows(accent, muted)...)
	status := clean(m.status)
	if m.progress != nil && !m.sidebarTransfers() {
		status = m.queueProgress()
	}
	if status != "" {
		icon := ""
		if m.progress != nil && !m.sidebarTransfers() {
			icon = ""
		}
		lines = append(lines, ansi.Truncate(accent.Render(icon)+"  "+status, max(1, m.width), "…"))
	}
	badge, help := "NORMAL", []shortcut{{"Enter", "save"}, {"o", "open"}, {"?", "help"}, {"/", "search"}, {"v", "select"}, {":", "commands"}}
	if m.loadErr != nil {
		help = []shortcut{{"Ctrl+R", "retry"}, {":q", "quit"}}
	}
	switch m.mode {
	case visual:
		first, last := m.selection()
		badge, help = fmt.Sprintf("VISUAL · %d", last-first+1), []shortcut{{"Enter", "save selection"}, {"o", "open"}, {"Esc", "cancel"}}
	case searchMode:
		badge, help = "SEARCH", []shortcut{{"Enter", "browse matches"}, {"Ctrl+S", "bookmark"}, {"Tab", "complete filter"}, {"Esc", "cancel"}}
	}
	if m.bookmarkName != nil {
		lines[1] = ansi.Truncate("  "+m.bookmarkName.View(), max(1, m.width), "…")
		badge, help = "BOOKMARK", []shortcut{{"Enter", "save"}, {"Esc", "cancel"}}
	}
	view.SetContent(m.withFooter(lines, badge, help, accent, muted))
	return view
}

func (m model) header(title, detail string, accent, muted lipgloss.Style) string {
	title = "  " + title
	gap := m.width - ansi.StringWidth(title) - ansi.StringWidth(detail) - 2
	if detail == "" || gap < 3 {
		return accent.Render(ansi.Truncate(title, max(1, m.width), "…"))
	}
	return accent.Render(title) + strings.Repeat(" ", gap) + muted.Render(detail)
}

type shortcut struct{ key, action string }

func (m model) withFooter(lines []string, badge string, help []shortcut, accent, muted lipgloss.Style) string {
	if m.pendingG {
		help = []shortcut{{"g", "jump to first"}}
	}
	footer := "  "
	edges := lipgloss.NewStyle().Foreground(lipgloss.Color(palettes[m.cfg.Colorscheme].highlight))
	for _, h := range help {
		item := edges.Render("‹") + accent.Render(h.key) + edges.Render("›") + " " + muted.Render(h.action)
		if ansi.StringWidth(footer)+ansi.StringWidth(item)+ansi.StringWidth(badge)+5 > m.width {
			break
		}
		footer += item + "   "
	}
	if badge != "" {
		footer += strings.Repeat(" ", max(0, m.width-ansi.StringWidth(footer)-ansi.StringWidth(badge)-2)) + muted.Render(badge)
	}
	maxLines := max(0, m.height-1)
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	for len(lines) < maxLines {
		lines = append(lines, "")
	}
	lines = append(lines, ansi.Truncate(footer, max(1, m.width), "…"))
	return strings.Join(lines, "\n")
}

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	path := filepath.Join(home, ".config", "sej-search", "config.json")
	cfg, err := loadConfig(path, home)
	if err != nil {
		fmt.Fprintln(os.Stderr, path+":", err)
		os.Exit(1)
	}
	dir := flag.String("dir", cfg.DownloadDir, "download directory")
	flag.Parse()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	input := textinput.New()
	input.SetVirtualCursor(true)
	input.Prompt = "  "
	input.Placeholder = "search files or courses"
	input.Focus()
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = filepath.Join(home, ".cache")
	}
	m := model{ctx: ctx, mode: searchMode, input: input, cfg: cfg, configPath: path, cachePath: filepath.Join(cacheDir, "sej-search", "files.json"), loadingIndex: true, dir: *dir, width: 80, height: 24}
	if _, err := tea.NewProgram(m).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
