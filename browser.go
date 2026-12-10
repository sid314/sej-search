package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m model) splitView() bool { return m.width >= 100 && m.height >= 18 }

func (m model) sidebarTransfers() bool {
	return m.progress != nil && m.splitView() && len(m.results) > 0
}

func (m model) fileListWidth() int {
	if m.splitView() {
		return m.width - min(46, m.width/3) - 3
	}
	return max(1, m.width)
}

func fileIcon(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		return ""
	case ".zip", ".rar", ".7z", ".gz":
		return ""
	case ".ppt", ".pptx", ".pptm", ".pps", ".ppsx", ".odp", ".key":
		return ""
	case ".doc", ".docx", ".docm", ".odt", ".rtf", ".pages":
		return ""
	case ".xls", ".xlsx", ".xlsm", ".ods", ".numbers", ".csv", ".tsv":
		return ""
	case ".txt", ".rst", ".log":
		return ""
	case ".md", ".markdown", ".mdx":
		return ""
	case ".tex", ".sty", ".bib":
		return ""
	case ".epub", ".mobi", ".azw", ".azw3", ".djvu":
		return ""

	case ".py", ".pyi", ".pyw", ".ipynb":
		return ""
	case ".go":
		return ""
	case ".rs":
		return ""
	case ".c", ".h":
		return ""
	case ".cc", ".cpp", ".cxx", ".hh", ".hpp", ".hxx":
		return ""
	case ".cs":
		return "󰌛"
	case ".java", ".jar":
		return ""
	case ".kt", ".kts":
		return ""
	case ".swift":
		return ""
	case ".js", ".mjs", ".cjs":
		return ""
	case ".ts", ".mts", ".cts":
		return ""
	case ".jsx", ".tsx":
		return ""
	case ".html", ".htm":
		return ""
	case ".css", ".scss", ".sass", ".less":
		return ""
	case ".php":
		return ""
	case ".rb", ".erb":
		return ""
	case ".lua":
		return ""
	case ".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd":
		return ""
	case ".sql":
		return ""
	case ".json", ".jsonl", ".yaml", ".yml", ".toml", ".xml":
		return ""
	case ".r", ".jl", ".m", ".dart", ".hs", ".scala", ".pl", ".ex", ".exs", ".zig", ".asm", ".f90":
		return ""

	case ".png", ".apng", ".jpg", ".jpeg", ".jfif", ".gif", ".bmp", ".tif", ".tiff", ".webp", ".avif", ".heic", ".heif", ".ico", ".dng", ".raw":
		return ""
	case ".svg", ".svgz", ".eps", ".ai":
		return ""
	case ".psd", ".xcf", ".kra":
		return "󰌨"
	case ".mp4", ".m4v", ".mov", ".mkv", ".webm", ".avi", ".wmv", ".flv", ".mpg", ".mpeg", ".ogv", ".3gp", ".m2ts", ".vob":
		return ""
	default:
		return ""
	}
}

func (m model) browserRows(accent, muted lipgloss.Style) []string {
	count := m.rows()
	if len(m.results) == 0 {
		if m.files != nil && count >= 5 && m.width >= 10 {
			return []string{"", muted.Render("   ╭────╮"), muted.Render("   │   │"), muted.Render("   ╰────╯")}
		}
		return nil
	}
	listWidth := m.fileListWidth()
	highlight := lipgloss.NewStyle().Foreground(lipgloss.Color(palettes[m.cfg.Colorscheme].highlight))
	start := m.selected / count * count
	first, last := m.selection()
	rows := make([]string, count)
	for i := start; i < min(start+count, len(m.results)); i++ {
		f := m.files[m.results[i]]
		marker := "  "
		selected := m.mode == visual && i >= first && i <= last
		if selected {
			marker = "│ "
			if i == first {
				marker = "╭ "
			}
			if i == last {
				marker = "╰ "
			}
		}
		if i == m.selected {
			marker = "▸ "
		}
		icon := fileIcon(f.Name)
		if !selected && i != m.selected {
			icon = highlight.Render(icon)
		}
		text := marker + icon + "  " + clean(f.Name)
		if listWidth >= 56 {
			meta := clean(strings.Join(f.Course.Codes, "/"))
			if !m.splitView() && f.Section != "" {
				meta = strings.TrimSpace(meta + "  " + clean(f.Section))
			}
			nameWidth := listWidth * 2 / 3
			text = ansi.Truncate(text, nameWidth, "…")
			if !selected && i != m.selected {
				meta = muted.Render(meta)
			}
			text += strings.Repeat(" ", nameWidth-ansi.StringWidth(text)+2) + meta
		}
		if _, tracked := m.history[f.Path]; tracked && listWidth > 2 {
			text = ansi.Truncate(text, listWidth-2, "…")
			text += strings.Repeat(" ", listWidth-ansi.StringWidth(text)-1) + highlight.Render("↓")
		} else {
			text = ansi.Truncate(text, listWidth, "…")
		}
		if i == m.selected || selected {
			text = accent.Render(text)
		}
		rows[i-start] = text
	}

	f := m.files[m.results[m.selected]]
	if !m.splitView() && m.height < 12 {
		return rows
	}
	panelWidth := listWidth
	panel := []string{muted.Render(ansi.Truncate("FILE DETAILS", panelWidth, "…"))}
	if m.splitView() {
		panelWidth = m.width - listWidth - 3
		panel = append(panel, accent.Render(ansi.Truncate(fileIcon(f.Name)+"  "+clean(f.Name), panelWidth, "…")))
		if !m.sidebarTransfers() || count >= 14 {
			panel = append(panel, "")
		}
	}
	var transfers []string
	if m.sidebarTransfers() {
		transfers = m.transferPanel(panelWidth, max(4, min(count/2, count-len(panel)-6)), accent, muted)
	}
	extraLines := max(0, count-len(panel)-6-len(transfers))
	add := func(label, value string) {
		if value == "" {
			return
		}
		prefix := fmt.Sprintf("%-9s", label)
		value = clean(value)
		if m.splitView() {
			width := panelWidth - len(prefix)
			lines := strings.Split(ansi.Wrap(value, width, ""), "\n")
			if len(lines) > extraLines+1 {
				lines = lines[:extraLines+1]
				last := len(lines) - 1
				lines[last] = ansi.Truncate(lines[last], width-1, "") + "…"
			}
			extraLines -= len(lines) - 1
			panel = append(panel, muted.Render(prefix)+lines[0])
			for _, line := range lines[1:] {
				panel = append(panel, strings.Repeat(" ", len(prefix))+line)
			}
			return
		}
		panel = append(panel, ansi.Truncate(muted.Render(prefix)+value, panelWidth, "…"))
	}
	add("Codes", strings.Join(f.Course.Codes, " / "))
	add("Course", f.Course.Title)
	add("Size", size(f.Size))
	add("Branch", f.Branch)
	add("Section", f.Section)
	if f.Semester > 0 {
		add("Semester", fmt.Sprint(f.Semester))
	}
	if !m.splitView() {
		return append(rows, panel...)
	}
	if len(transfers) > 0 {
		// Pin downloads to the foot of the inspector even as metadata wraps.
		panel = panel[:min(len(panel), count-len(transfers))]
		for len(panel) < count-len(transfers) {
			panel = append(panel, "")
		}
		panel = append(panel, transfers...)
	}
	// The inspector divider doubles as a scroll track. Scale the thumb to
	// the number of rows on screen and pin it to the end on the last page.
	total := len(m.results)
	thumb, top := 0, 0
	if total > count {
		thumb = max(1, count*count/total)
		top = min(start, total-count) * (count - thumb) / (total - count)
	}
	for i, row := range rows {
		divider := muted.Render(" │ ")
		if i >= top && i < top+thumb {
			divider = highlight.Render(" ┃ ")
		}
		rows[i] = row + strings.Repeat(" ", listWidth-ansi.StringWidth(row)) + divider
		if i < len(panel) {
			rows[i] += panel[i]
		}
	}
	return rows
}
