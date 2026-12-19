package events

import (
	"context"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

func TestLimitTruncates(t *testing.T) {
	src := make(chan domain.Event, 5)
	for i := 0; i < 5; i++ {
		src <- &chanEvent{}
	}
	close(src)

	var got int
	for range Limit(context.Background(), src, 2) {
		got++
	}
	if got != 2 {
		t.Fatalf("got %d events, want 2", got)
	}
}

func TestLimitDisabledWhenZero(t *testing.T) {
	src := make(chan domain.Event)
	if Limit(context.Background(), src, 0) != src {
		t.Fatal("limit 0 should return the source channel unchanged")
	}
}

func TestLimitSourceClosedEarly(t *testing.T) {
	src := make(chan domain.Event)
	go func() {
		src <- &chanEvent{}
		close(src)
	}()

	done := make(chan int)
	go func() {
		var got int
		for range Limit(context.Background(), src, 100) {
			got++
		}
		done <- got
	}()

	select {
	case got := <-done:
		if got != 1 {
			t.Fatalf("got %d events, want 1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("limit did not finish after source closed")
	}
}

// A cancelled context must release a forwarder blocked on an unbuffered send,
// otherwise every early dispatcher exit leaks a goroutine.
func TestLimitStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	src := make(chan domain.Event, 2)
	src <- &chanEvent{}
	src <- &chanEvent{}

	out := Limit(ctx, src, 10)
	if _, ok := <-out; !ok {
		t.Fatal("first event was not forwarded")
	}
	// At this point the forwarder holds the second event and is blocked
	// sending it: nobody is reading out until after the cancellation.
	cancel()

	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-out:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("limit did not stop after context cancellation")
		}
	}
}
