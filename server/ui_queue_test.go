package main

import "testing"

func TestUIClientQueueDropsOldest(t *testing.T) {
	c := &UIClient{msgs: make(chan []byte, 2), frames: make(chan []byte, 2), done: make(chan struct{})}
	for i := 1; i <= 3; i++ {
		c.pushMsg(i)
	}
	if len(c.msgs) != 2 {
		t.Fatalf("queue len = %d, want 2", len(c.msgs))
	}
	if got := string(<-c.msgs); got != "2" {
		t.Fatalf("oldest kept = %q, want 2", got)
	}
	if got := string(<-c.msgs); got != "3" {
		t.Fatalf("newest kept = %q, want 3", got)
	}
	// The queue must accept data again after the writer drained it.
	c.pushMsg(4)
	if got := string(<-c.msgs); got != "4" {
		t.Fatalf("post-drain push = %q", got)
	}
}

func TestUIClientPushAfterDoneClose(t *testing.T) {
	c := &UIClient{msgs: make(chan []byte, 2), frames: make(chan []byte, 2), done: make(chan struct{})}
	close(c.done)
	// The writer exits on done but publishers may still hold hub.mu briefly;
	// channels are never closed, so this must not panic.
	c.pushMsg(1)
	c.pushFrame([]byte("frame"))
	if len(c.msgs) != 1 || len(c.frames) != 1 {
		t.Fatalf("post-close queues: msgs=%d frames=%d", len(c.msgs), len(c.frames))
	}
}

func TestUIClientFramesDropOldest(t *testing.T) {
	c := &UIClient{msgs: make(chan []byte, 1), frames: make(chan []byte, 2), done: make(chan struct{})}
	for i := 1; i <= 3; i++ {
		c.pushFrame([]byte{byte(i)})
	}
	if got := (<-c.frames)[0]; got != 2 {
		t.Fatalf("oldest frame kept = %d, want 2", got)
	}
	if got := (<-c.frames)[0]; got != 3 {
		t.Fatalf("newest frame kept = %d, want 3", got)
	}
}

func TestUIClientPushNeverBlocks(t *testing.T) {
	c := &UIClient{msgs: make(chan []byte, 4), frames: make(chan []byte, 2), done: make(chan struct{})}
	for i := 0; i < 10_000; i++ {
		c.pushMsg(i)
		c.pushFrame([]byte("frame"))
	}
	if len(c.msgs) != 4 || len(c.frames) != 2 {
		t.Fatalf("unexpected queue sizes: msgs=%d frames=%d", len(c.msgs), len(c.frames))
	}
}
