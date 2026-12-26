package bash

import (
	"context"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// blockingEvent is a minimal domain.Event used to occupy the output channel
// while no consumer is reading, simulating a dispatcher that stopped early.
type blockingEvent struct{}

func (blockingEvent) Type() string           { return "test" }
func (blockingEvent) Time() time.Time        { return time.Time{} }
func (blockingEvent) Source() string         { return "test" }
func (blockingEvent) String() string         { return "test" }
func (blockingEvent) Fields() map[string]any { return nil }

// TestMockProducerStopsOnCancelWithFullChannel verifies that a mock generator
// never leaks its goroutine when the consumer abandons a full event channel.
func TestMockProducerStopsOnCancelWithFullChannel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch := make(chan domain.Event, 1)
	ch <- blockingEvent{} // full channel, no reader

	m := &mockImpl{tick: 5 * time.Millisecond}
	if err := m.Start(ctx, ch); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// Let the generator reach the blocked send before cancelling.
	time.Sleep(40 * time.Millisecond)
	cancel()

	deadline := time.Now().Add(time.Second)
	for m.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if m.IsRunning() {
		t.Fatal("mock generator still running after cancellation while its send was blocked")
	}

	// The generator owns the channel and must close it on exit.
	if _, ok := <-ch; !ok {
		t.Fatal("initial event missing from channel")
	}
	select {
	case _, ok := <-ch:
		if ok {
			t.Error("event channel was not closed after generator exit")
		}
	case <-time.After(time.Second):
		t.Error("timed out waiting for event channel to close")
	}
}
