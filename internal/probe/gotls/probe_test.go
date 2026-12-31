package gotls

import (
	"context"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// testConfig satisfies domain.Configuration without pulling internal/config
// into a probe package (forbidden by internal/archtest rule 3).
type testConfig struct{}

func (testConfig) Validate() error { return nil }
func (testConfig) GetDebug() bool  { return false }

// TestMockLoopStopsOnCancelWithFullChannel verifies the producer-side channel
// contract documented in docs/ARCHITECTURE.md: every send must select on the
// probe context so an abandoned Events() channel cannot strand the generator,
// and the generator still closes its channel on exit.
func TestMockLoopStopsOnCancelWithFullChannel(t *testing.T) {
	m := &mockImpl{tick: time.Millisecond}
	ch := make(chan domain.Event) // unbuffered: the first send blocks
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx, ch); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Give the generator time to reach the blocked send on the unbuffered
	// channel, then simulate a dispatcher that has stopped reading.
	time.Sleep(30 * time.Millisecond)
	if err := m.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("unexpected event after Stop")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("mock loop did not exit after Stop: producer goroutine leaked")
	}
	if m.IsRunning() {
		t.Fatal("implementation should not report running after its loop exited")
	}
}

// TestProbeLifecycleGuards ensures the shared facade honors the domain.Probe
// contract even before Initialize and rejects a second Start (which would
// spawn a second generator closing the same channel and panic the process).
func TestProbeLifecycleGuards(t *testing.T) {
	p, err := NewProbe()
	if err != nil {
		t.Fatalf("NewProbe: %v", err)
	}
	if p.IsRunning() {
		t.Fatal("uninitialized probe must not report running")
	}
	if err := p.Start(context.Background()); err == nil {
		t.Fatal("Start on an uninitialized probe should fail")
	}
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("Stop on an uninitialized probe: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close on an uninitialized probe: %v", err)
	}

	if err := p.Initialize(context.Background(), testConfig{}); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := p.Start(context.Background()); err == nil {
		t.Fatal("second Start should fail instead of spawning a second generator")
	}
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// Close is part of the domain.Probe contract; even without an explicit Stop
// it must release the generator and let Events() close.
func TestProbeCloseStopsGenerator(t *testing.T) {
	p, err := NewProbe()
	if err != nil {
		t.Fatalf("NewProbe: %v", err)
	}
	if err := p.Initialize(context.Background(), testConfig{}); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-p.Events():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("Events() did not close after Close")
		}
	}
}
