package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type catalog struct {
	files []file
	err   error
}
type saved struct {
	path string
	err  error
}
type tick struct{ progress *counter }

func pulse(p *counter) tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return tick{p} })
}

type model struct {
	ctx                     context.Context
	input                   textinput.Model
	dir                     string
	files                   []file
	results                 []int
	selected, width, height int
	loadErr                 error
	status, downloading     string
	activePath              string
	queue                   []file
	progress                *counter
	cancel                  context.CancelFunc
	quitting                bool
}

func (m model) fetch() tea.Msg { f, e := load(m.ctx); return catalog{f, e} }
func (m model) Init() tea.Cmd  { return tea.Batch(m.fetch, textinput.Blink) }
func (m model) rows() int      { return max(1, m.height-9) }
func (m *model) filter()       { m.results = search(m.files, m.input.Value()); m.selected = 0 }

func (m *model) startNext() tea.Cmd {
	f := m.queue[0]
	m.queue = m.queue[1:]
	ctx, cancel := context.WithCancel(m.ctx)
	p := new(counter)
	m.progress, m.cancel, m.downloading, m.activePath = p, cancel, f.Name, f.Path
	dir := m.dir
	return tea.Batch(pulse(p), func() tea.Msg {
		path, err := download(ctx, f, dir, p)
		return saved{path, err}
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		m.input.Width = max(1, v.Width-5)
	case catalog:
		m.files, m.loadErr = v.files, v.err
		m.filter()
	case saved:
		m.cancel()
		m.progress = nil
		if m.quitting {
			return m, tea.Quit
		}
		if v.err != nil {
			m.status = "Download failed: " + v.err.Error()
		} else {
			m.status = "Saved " + v.path
		}
		if len(m.queue) > 0 {
			cmd := m.startNext()
			return m, cmd
		}
	case tick:
		if m.progress == v.progress && m.progress != nil {
			return m, pulse(m.progress)
		}
	case tea.KeyMsg:
		switch v.String() {
		case "ctrl+c", "esc":
			if m.progress != nil {
				m.quitting = true
				m.cancel()
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+r":
			if m.loadErr != nil {
				m.loadErr = nil
				return m, m.fetch
			}
			return m, nil
		case "up", "down", "pgup", "pgdown":
			step := map[string]int{"up": -1, "down": 1, "pgup": -m.rows(), "pgdown": m.rows()}[v.String()]
			m.selected = max(0, min(len(m.results)-1, m.selected+step))
			return m, nil
		case "enter":
			if m.quitting || len(m.results) == 0 {
				return m, nil
			}
			f := m.files[m.results[m.selected]]
			if m.progress != nil && m.activePath == f.Path {
				return m, nil
			}
			for _, pending := range m.queue {
				if pending.Path == f.Path {
					return m, nil
				}
			}
			m.queue = append(m.queue, f)
			if m.progress != nil {
				return m, nil
			}
			cmd := m.startNext()
			return m, cmd
		}
	}
	old := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != old {
		m.filter()
	}
	return m, cmd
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

var accent = lipgloss.NewStyle().Foreground(lipgloss.Color("44")).Bold(true)
var muted = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))

func (m model) View() string {
	clip := func(s string) string { return ansi.Truncate(clean(s), max(1, m.width), "…") }
	lines := []string{accent.Render(clip("SADAQAH-E-JARIYAH  /  File search")), m.input.View()}
	label := fmt.Sprintf("%d matches  /  %d files", len(m.results), len(m.files))
	switch {
	case m.loadErr != nil:
		label = "Index failed: " + m.loadErr.Error()
	case m.files == nil:
		label = "Loading archive index…"
	case len(m.results) == 0:
		label = "No matches. Try a shorter name or course code."
	}
	lines = append(lines, muted.Render(clip(label)))
	start := m.selected / m.rows() * m.rows()
	for i := start; i < min(start+m.rows(), len(m.results)); i++ {
		f := m.files[m.results[i]]
		text := f.Name
		if m.width >= 65 {
			left := m.width * 3 / 5
			name := ansi.Truncate(clean(text), left, "…")
			text = name + strings.Repeat(" ", left-ansi.StringWidth(name)) + "  " + strings.Join(f.Course.Codes, "/") + "  " + f.Section
		}
		if i == m.selected {
			lines = append(lines, accent.Render(clip("› "+text)))
		} else {
			lines = append(lines, clip("  "+text))
		}
	}
	if len(m.results) > 0 {
		f := m.files[m.results[m.selected]]
		sem := ""
		if f.Semester > 0 {
			sem = fmt.Sprintf(" · Sem %d", f.Semester)
		}
		lines = append(lines, "", clip(strings.TrimSpace(strings.Join(f.Course.Codes, "/")+" "+f.Course.Title)), clip(size(f.Size)+" · "+f.Branch+sem+" · "+f.Section), muted.Render(clip(f.Path)))
	}
	status := m.status
	if m.progress != nil {
		status = fmt.Sprintf("%d queued · Downloading · %s · %s", len(m.queue), size(m.progress.Load()), m.downloading)
	}
	if status != "" {
		lines = append(lines, clip(status))
	}
	help := "↑↓ select · PgUp/PgDn page · Enter queue download · Esc quit"
	if m.loadErr != nil {
		help = "Ctrl+R retry · Esc quit"
	}
	lines = append(lines, muted.Render(clip(help)))
	return strings.Join(lines, "\n")
}

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	dir := flag.String("dir", filepath.Join(home, "Downloads"), "download directory")
	flag.Parse()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	input := textinput.New()
	input.Prompt = "⌕ "
	input.Placeholder = "Subject name, course code, filename, branch, section…"
	input.CharLimit = 180
	input.Focus()
	m := model{ctx: ctx, input: input, dir: *dir, width: 80, height: 24}
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
