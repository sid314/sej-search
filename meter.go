package main

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// A negative fraction is an indeterminate transfer. Its light travels across
// the track on the existing download tick, independently of the byte count.
func (m model) meter(fraction float64, width int) string {
	p, ok := palettes[m.cfg.Colorscheme]
	if !ok {
		p = palettes["mocha"]
	}
	track := lipgloss.NewStyle().Foreground(lipgloss.Color(p.muted)).Faint(true)
	width = max(1, width)
	if fraction < 0 {
		head := m.transferFrame % width
		return track.Render(strings.Repeat("┄", head)) +
			lipgloss.NewStyle().Foreground(lipgloss.Color(p.highlight)).Render("◆") +
			track.Render(strings.Repeat("┄", width-head-1))
	}
	units := int(min(1.0, fraction) * float64(width*8))
	full, partial := units/8, units%8
	colors := lipgloss.Blend1D(max(2, width), lipgloss.Color(p.accent), lipgloss.Color(p.highlight))
	var b strings.Builder
	for i := 0; i < full; i++ {
		b.WriteString(lipgloss.NewStyle().Foreground(colors[i]).Render("█"))
	}
	if partial > 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(colors[full]).Render(string([]rune(" ▏▎▍▌▋▊▉")[partial])))
		full++
	}
	b.WriteString(track.Render(strings.Repeat("┄", width-full)))
	return b.String()
}
