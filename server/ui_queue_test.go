package main

import (
	"testing"

	"github.com/gorilla/websocket"
)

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

func TestEventToUISkipsTrafer(t *testing.T) {
	h := &Hub{
		devices: map[string]*Device{"uid-1": {WorkerNick: "wk"}},
		connUid: map[*websocket.Conn]string{},
		ui:      map[*websocket.Conn]*UIClient{},
	}
	newCli := func(role string, nick string) (*websocket.Conn, *UIClient) {
		conn := &websocket.Conn{}
		c := &UIClient{
			user: &User{ID: "u-" + role, Role: role, Nick: nick},
			msgs: make(chan []byte, 4), frames: make(chan []byte, 4), done: make(chan struct{}),
		}
		h.ui[conn] = c
		return conn, c
	}
	_, trafer := newCli(RoleTrafer, "")
	_, owner := newCli(RoleOwner, "")
	_, wrongWorker := newCli(RoleWorker, "outro")
	_, rightWorker := newCli(RoleWorker, "wk")

	h.eventToUILocked(map[string]any{"event": "sms_in"}, "uid-1")
	if n := len(trafer.msgs); n != 0 {
		t.Fatalf("trafer received %d live events", n)
	}
	if n := len(owner.msgs); n != 1 {
		t.Fatalf("owner received %d events, want 1", n)
	}
	if n := len(wrongWorker.msgs); n != 0 {
		t.Fatalf("foreign worker received %d events", n)
	}
	if n := len(rightWorker.msgs); n != 1 {
		t.Fatalf("owning worker received %d events, want 1", n)
	}
}
