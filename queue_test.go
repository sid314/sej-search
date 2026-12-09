package main

import (
	"context"
	"errors"
	"testing"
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
