package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestQueueRemoveAndRetry(t *testing.T) {
	m := model{ctx: context.Background(), queue: []file{{Path: "first"}, {Path: "second"}}, openAfter: map[string]bool{"first": true, "second": true}}
	m.startNext()
	m.command("queue")
	m.queueKey("j")
	m.queueKey("d")
	if len(m.queue) != 0 || m.openAfter["second"] {
		t.Fatal("waiting item was not removed")
	}
	next, _ := m.Update(saved{err: errors.New("offline")})
	m = next.(model)
	if len(m.failed) != 1 {
		t.Fatal("failed item lost")
	}
	cmd := m.queueKey("r")
	if cmd == nil || len(m.failed) != 0 || !m.openAfter["first"] || m.activeFile.Path != "first" {
		t.Fatal("retry did not restore the job")
	}
	m.cancel()
}

func TestTransferPanelOverflow(t *testing.T) {
	m := model{width: 120, height: 24, files: []file{{Name: "selected.pdf"}}, cfg: config{Colorscheme: "mocha"}, progress: new(counter), downloading: "active.pdf", queue: make([]file, 20)}
	m.filter("")
	m.progress.expected.Store(100)
	m.progress.Store(40)
	for i := range m.queue {
		m.queue[i] = file{Name: "waiting.pdf", Size: 100}
	}
	content := ansi.Strip(m.View().Content)
	if !strings.Contains(content, " │ DOWNLOADS") || !strings.Contains(content, "40%  active.pdf") || !strings.Contains(content, "wait  waiting.pdf") || !strings.Contains(content, "more · :queue") || strings.Count(content, "active.pdf") != 1 {
		t.Fatal(content)
	}
	for _, line := range strings.Split(content, "\n") {
		if ansi.StringWidth(line) > m.width {
			t.Fatalf("overflow: %s", line)
		}
	}
	m.width = 60
	content = ansi.Strip(m.View().Content)
	if strings.Contains(content, "DOWNLOADS") || !strings.Contains(content, "left of") {
		t.Fatal(content)
	}
}

func TestMeterWidthAndMotion(t *testing.T) {
	for name := range palettes {
		m := model{cfg: config{Colorscheme: name}}
		for _, fraction := range []float64{-1, 0, 0.01, 0.5, 0.99, 1} {
			for _, width := range []int{1, 7, 46} {
				if got := ansi.StringWidth(m.meter(fraction, width)); got != width {
					t.Fatalf("%s meter at %.2f: width %d, want %d", name, fraction, got, width)
				}
			}
		}
	}
	m := model{}
	first := ansi.Strip(m.meter(-1, 5))
	m.transferFrame++
	if next := ansi.Strip(m.meter(-1, 5)); next == first || !strings.Contains(next, "◆") {
		t.Fatalf("indeterminate meter did not advance: %q -> %q", first, next)
	}
}
