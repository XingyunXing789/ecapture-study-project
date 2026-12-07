package events

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/output"
)

type sinkWriter struct {
	buf strings.Builder
}

func (w *sinkWriter) Write(p []byte) error {
	w.buf.Write(p)
	return nil
}

func (w *sinkWriter) Close() error { return nil }

type chanEvent struct{}

func (e *chanEvent) Type() string           { return "test" }
func (e *chanEvent) Time() time.Time        { return time.Unix(0, 0) }
func (e *chanEvent) Source() string         { return "src" }
func (e *chanEvent) String() string         { return "body" }
func (e *chanEvent) Fields() map[string]any { return map[string]any{"a": 1} }

func TestDispatcherDeliversAndDrains(t *testing.T) {
	w := &sinkWriter{}
	d, err := NewDispatcher(output.TextEncoder{}, w)
	if err != nil {
		t.Fatalf("new dispatcher: %v", err)
	}
	ch := make(chan domain.Event, 4)
	ch <- &chanEvent{}
	close(ch)

	if err := d.Run(context.Background(), ch); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(w.buf.String(), "body") {
		t.Fatalf("event not delivered: %q", w.buf.String())
	}
}

func TestDispatcherStopsOnContextCancel(t *testing.T) {
	w := &sinkWriter{}
	d, _ := NewDispatcher(output.TextEncoder{}, w)
	ch := make(chan domain.Event) // never closed, never sent
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx, ch) }()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("dispatcher did not stop on cancel")
	}
}

func TestDispatcherNeedsWriter(t *testing.T) {
	if _, err := NewDispatcher(output.TextEncoder{}); err == nil {
		t.Fatal("dispatcher without writers should error")
	}
}

func TestDispatcherMatcherFiltersAndCounts(t *testing.T) {
	w := &sinkWriter{}
	d, err := NewDispatcher(output.TextEncoder{}, w)
	if err != nil {
		t.Fatalf("new dispatcher: %v", err)
	}
	// Drop every event: matcher always false.
	d.SetMatcher(func(domain.Event) bool { return false })

	ch := make(chan domain.Event, 3)
	ch <- &chanEvent{}
	ch <- &chanEvent{}
	ch <- &chanEvent{}
	close(ch)

	if err := d.Run(context.Background(), ch); err != nil {
		t.Fatalf("run: %v", err)
	}
	if w.buf.Len() != 0 {
		t.Fatalf("filtered events should not be written: %q", w.buf.String())
	}
	processed, dropped := d.Stats()
	if processed != 3 || dropped != 3 {
		t.Fatalf("expected 3 processed / 3 dropped, got %d/%d", processed, dropped)
	}
}
