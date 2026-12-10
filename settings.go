package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type config struct {
	Bookmarks       map[string]string `json:"bookmarks,omitempty"`
	DownloadDir     string            `json:"download_directory"`
	Colorscheme     string            `json:"colorscheme"`
	Programs        map[string]string `json:"programs"`
	CacheInterval   string            `json:"index_refresh_interval"`
	CourseFilenames bool              `json:"course_filenames"`
}

type palette struct{ text, accent, muted, highlight string }

var palettes = map[string]palette{
	"latte":      {"#4c4f69", "#1e66f5", "#6c6f85", "#179299"},
	"frappe":     {"#c6d0f5", "#8caaee", "#a5adce", "#81c8be"},
	"macchiato":  {"#cad3f5", "#8aadf4", "#a5adcb", "#8bd5ca"},
	"mocha":      {"#cdd6f4", "#89b4fa", "#a6adc8", "#94e2d5"},
	"everforest": {"#d3c6aa", "#a7c080", "#9da9a0", "#e69875"},
	"dracula":    {"#f8f8f2", "#bd93f9", "#969bc1", "#8be9fd"},
	"gruvbox":    {"#ebdbb2", "#fabd2f", "#a89984", "#8ec07c"},
}

func loadConfig(path, home string) (config, error) {
	cfg := config{DownloadDir: filepath.Join(home, "Downloads"), Colorscheme: "mocha", Programs: map[string]string{}, CacheInterval: "24h", CourseFilenames: true}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, cfg.save(path)
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if _, ok := palettes[cfg.Colorscheme]; !ok || cfg.DownloadDir == "" {
		return cfg, errors.New("invalid colorscheme or empty download directory")
	}
	if cfg.Programs == nil {
		cfg.Programs = map[string]string{}
	}
	if d, err := time.ParseDuration(cfg.CacheInterval); err != nil || d <= 0 {
		return cfg, errors.New("index_refresh_interval must be a positive duration, e.g. 24h")
	}
	return cfg, nil
}

func (c config) save(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".sej-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

type openError struct{ err error }

func openFile(path string, cfg config) tea.Cmd {
	program := cfg.Programs[strings.ToLower(filepath.Ext(path))]
	return func() tea.Msg {
		abs, err := filepath.Abs(path)
		if err != nil {
			return openError{err}
		}
		args := []string{abs}
		if program == "" {
			switch runtime.GOOS {
			case "darwin":
				program = "open"
			case "windows":
				program = "rundll32.exe"
				args = []string{"url.dll,FileProtocolHandler", abs}
			default:
				program = "xdg-open"
			}
		}
		if err := exec.Command(program, args...).Run(); err != nil {
			return openError{fmt.Errorf("%s (%s): %w", filepath.Base(path), program, err)}
		}
		return nil
	}
}

func (m *model) applyConfig(cfg config) bool {
	if err := cfg.save(m.configPath); err != nil {
		m.status = "Settings not saved: " + err.Error()
		return false
	}
	if cfg.DownloadDir != m.cfg.DownloadDir {
		m.dir = cfg.DownloadDir
	}
	m.cfg = cfg
	m.status = "Settings saved"
	return true
}

func (m *model) command(value string) tea.Cmd {
	args := strings.Fields(value)
	if len(args) == 0 {
		return nil
	}
	switch {
	case len(args) == 1 && args[0] == "help":
		m.showHelp()
	case len(args) == 1 && args[0] == "bookmarks":
		m.mode, m.panelRow, m.status = bookmarksMode, 0, ""
	case len(args) == 1 && (args[0] == "q" || args[0] == "quit"):
		return m.quit()
	case len(args) == 1 && args[0] == "settings":
		m.mode, m.settingRow, m.status = settingsMode, 0, ""
	case len(args) == 1 && args[0] == "downloads":
		m.mode, m.panelRow, m.status = downloadsMode, 0, ""
	case len(args) == 1 && args[0] == "queue":
		m.mode, m.panelRow, m.status = queueMode, 0, ""
	case len(args) == 1 && args[0] == "update":
		return m.refreshIndex()
	case args[0] == "colorscheme":
		if len(args) == 2 {
			m.setScheme(args[1])
		} else {
			m.status = schemeHint
		}
	default:
		m.status = "Unknown command: :" + value
	}
	return nil
}

var schemeHint = "Themes: " + strings.Join(slices.Sorted(maps.Keys(palettes)), ", ")

func commandMatches(value string) []string {
	value = strings.TrimLeft(value, " \t")
	command, arg, hasArg := strings.Cut(value, " ")
	if hasArg && command != "colorscheme" {
		return nil
	}
	options := []string{"settings", "colorscheme", "update", "downloads", "queue", "bookmarks", "help", "q", "quit"}
	prefix, lead := command, ""
	if hasArg {
		options = slices.Sorted(maps.Keys(palettes))
		prefix, lead = strings.ToLower(strings.TrimSpace(arg)), "colorscheme "
	}
	var matches []string
	for _, name := range options {
		if strings.HasPrefix(name, prefix) {
			matches = append(matches, lead+name)
		}
	}
	return matches
}

func (m *model) completeInput(backward bool) {
	if len(m.completions) == 0 {
		if m.mode == searchMode {
			m.completions = filterCompletions(m.input.Value(), m.files)
		} else {
			m.completions = commandMatches(m.input.Value())
		}
	}
	n := len(m.completions)
	if n == 0 {
		return
	}
	i := slices.Index(m.completions, m.input.Value())
	if backward {
		if i < 0 {
			i = 0
		}
		i = (i + n - 1) % n
	} else {
		i = (i + 1) % n
	}
	value := m.completions[i]
	if n == 1 && value == "colorscheme" {
		value += " "
		m.completions = nil
	}
	m.input.SetValue(value)
	m.input.CursorEnd()
	if m.mode == searchMode {
		m.filter(value)
		if strings.HasSuffix(value, ":") && n == 1 {
			m.completions = nil
		}
	}
}

func (m *model) setScheme(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if _, ok := palettes[name]; !ok {
		m.status = schemeHint
		return false
	}
	cfg := m.cfg
	cfg.Colorscheme = name
	return m.applyConfig(cfg)
}

func (m model) settingsView(accent, muted lipgloss.Style, clip func(string) string) string {
	naming := "off"
	if m.cfg.CourseFilenames {
		naming = "on"
	}
	type row struct{ icon, label, value string }
	rows := []row{
		{"", "Download directory", m.cfg.DownloadDir},
		{"", "Theme", m.cfg.Colorscheme},
		{"", "Index refresh interval", m.cfg.CacheInterval},
		{"", "Course code/title in filenames", naming},
	}
	for _, ext := range slices.Sorted(maps.Keys(m.cfg.Programs)) {
		rows = append(rows, row{"", ext + " opener", m.cfg.Programs[ext]})
	}
	rows = append(rows, row{"+", "Add file opener", ""})
	labelWidth := 0
	for _, r := range rows {
		labelWidth = max(labelWidth, ansi.StringWidth(clean(r.label)))
	}
	labelWidth = min(labelWidth, max(1, (m.width-7)/2))
	var lines []string
	if m.height >= 6 {
		lines = append(lines, m.header("  Settings", "", accent, muted), "")
	}
	action := "edit"
	if m.settingRow == 3 {
		action = "toggle"
	} else if m.settingRow == len(rows)-1 {
		action = "add"
	}
	help := "Enter " + action + "   Esc back   j/k move"
	if m.settingRow >= firstOpenerRow && m.settingRow < len(rows)-1 {
		help += "   d remove"
	}
	var notices []string
	if m.mode == settingEdit {
		help = "Enter save   Esc cancel"
		notices = append(notices, m.input.View())
	}
	if m.status != "" {
		notices = append(notices, muted.Render(clip(m.status)))
	}
	count := max(1, m.height-len(lines)-len(notices)-1)
	start := m.settingRow / count * count
	for i := start; i < min(start+count, len(rows)); i++ {
		r := rows[i]
		if m.mode == settingEdit && i == m.settingRow {
			r.value = ""
		}
		label := ansi.Truncate(clean(r.label), labelWidth, "…")
		text := r.icon + strings.Repeat(" ", 3-ansi.StringWidth(r.icon)) + label
		if r.value != "" {
			text += strings.Repeat(" ", labelWidth-ansi.StringWidth(label)+2) + r.value
		}
		if i == m.settingRow {
			lines = append(lines, accent.Render(clip("› "+text)))
		} else {
			lines = append(lines, clip("  "+text))
		}
	}
	lines = append(lines, notices...)
	if len(lines)+1 < m.height {
		lines = append(lines, "")
	}
	if len(lines) < m.height {
		lines = append(lines, muted.Render(clip("  "+help)))
	}
	return strings.Join(lines, "\n")
}

const firstOpenerRow = 4

func (m *model) settingsKey(v tea.KeyPressMsg, key string) tea.Cmd {
	extensions := slices.Sorted(maps.Keys(m.cfg.Programs))
	ext := ""
	if m.settingRow >= firstOpenerRow && m.settingRow < len(extensions)+firstOpenerRow {
		ext = extensions[m.settingRow-firstOpenerRow]
	}
	if m.mode == settingEdit {
		oldInterval := m.cfg.CacheInterval
		switch key {
		case "enter":
			if !m.saveField(ext) {
				return nil
			}
		case "esc":
			m.status = ""
		default:
			return m.edit(v)
		}
		m.input.Blur()
		m.mode = settingsMode
		if oldInterval != m.cfg.CacheInterval && !m.loadingIndex {
			return m.scheduleIndex()
		}
		return nil
	}
	switch key {
	case "esc":
		m.mode = normal
	case "j", "down":
		m.settingRow = min(len(extensions)+firstOpenerRow, m.settingRow+1)
	case "k", "up":
		m.settingRow = max(0, m.settingRow-1)
	case "d":
		if ext != "" {
			cfg := m.cfg
			cfg.Programs = maps.Clone(cfg.Programs)
			delete(cfg.Programs, ext)
			m.applyConfig(cfg)
		}
	case "enter":
		if m.settingRow == 3 {
			cfg := m.cfg
			cfg.CourseFilenames = !cfg.CourseFilenames
			m.applyConfig(cfg)
			return nil
		}
		m.mode = settingEdit
		m.input.Prompt = "> "
		m.input.Placeholder = ""
		value := ""
		switch m.settingRow {
		case 0:
			value, m.status = m.cfg.DownloadDir, "Download directory (absolute path or ~/...)"
		case 1:
			value, m.status = m.cfg.Colorscheme, schemeHint
		case 2:
			value, m.status = m.cfg.CacheInterval, "Refresh interval (e.g. 30m, 24h, 168h)"
		default:
			m.status = "Use extension = executable, e.g. .pdf = evince"
			if ext != "" {
				value = ext + " = " + m.cfg.Programs[ext]
			}
		}
		m.input.SetValue(value)
		m.input.CursorEnd()
		return m.input.Focus()
	}
	return nil
}

func (m *model) saveField(oldExt string) bool {
	value := strings.TrimSpace(m.input.Value())
	cfg := m.cfg
	switch m.settingRow {
	case 0:
		if value == "~" || strings.HasPrefix(value, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				m.status = err.Error()
				return false
			}
			value = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(value, "~"), "/"))
		}
		if !filepath.IsAbs(value) {
			m.status = "Use an absolute path or ~/..."
			return false
		}
		cfg.DownloadDir = filepath.Clean(value)
	case 1:
		return m.setScheme(value)
	case 2:
		if d, err := time.ParseDuration(value); err != nil || d <= 0 {
			m.status = "Enter a positive duration, e.g. 30m or 24h"
			return false
		}
		cfg.CacheInterval = value
	default:
		ext, program, _ := strings.Cut(value, "=")
		ext = "." + strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
		program = strings.TrimSpace(program)
		if ext == "." || strings.ContainsAny(ext[1:], "./\\ \t") || program == "" {
			m.status = "Use extension = executable, e.g. .pdf = evince"
			return false
		}
		cfg.Programs = maps.Clone(cfg.Programs)
		delete(cfg.Programs, oldExt)
		cfg.Programs[ext] = program
	}
	return m.applyConfig(cfg)
}
