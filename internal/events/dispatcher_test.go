package events

import (
	"context"
	"errors"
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

func TestTopSourcesOrdering(t *testing.T) {
	w := &sinkWriter{}
	d, err := NewDispatcher(output.TextEncoder{}, w)
	if err != nil {
		t.Fatalf("new dispatcher: %v", err)
	}
	ch := make(chan domain.Event, 5)
	ch <- &srcEvent{src: "b"}
	ch <- &srcEvent{src: "a"}
	ch <- &srcEvent{src: "a"}
	ch <- &srcEvent{src: "a"}
	ch <- &srcEvent{src: "b"}
	close(ch)

	if err := d.Run(context.Background(), ch); err != nil {
		t.Fatalf("run: %v", err)
	}
	top := d.TopSources(2)
	if len(top) != 2 {
		t.Fatalf("expected 2 sources, got %d", len(top))
	}
	if top[0].Source != "a" || top[0].Count != 3 {
		t.Fatalf("expected a=3 first, got %+v", top[0])
	}
	if top[1].Source != "b" || top[1].Count != 2 {
		t.Fatalf("expected b=2 second, got %+v", top[1])
	}
}

type srcEvent struct{ src string }

func (e *srcEvent) Type() string           { return "src" }
func (e *srcEvent) Time() time.Time        { return time.Unix(0, 0) }
func (e *srcEvent) Source() string         { return e.src }
func (e *srcEvent) String() string         { return e.src }
func (e *srcEvent) Fields() map[string]any { return map[string]any{"src": e.src} }

var errBoom = errors.New("boom")

type failingWriter struct {
	writeErr error
	closeErr error
	closed   bool
}

func (w *failingWriter) Write([]byte) error { return w.writeErr }
func (w *failingWriter) Close() error {
	w.closed = true
	return w.closeErr
}

// A failing writer used to be logged to stderr and ignored: every captured
// event was lost while Run returned nil and the CLI exited 0. The error must
// reach the caller, and the writers must still be closed.
func TestDispatcherReturnsWriteError(t *testing.T) {
	bad := &failingWriter{writeErr: errBoom}
	d, err := NewDispatcher(output.TextEncoder{}, bad)
	if err != nil {
		t.Fatalf("new dispatcher: %v", err)
	}
	ch := make(chan domain.Event, 1)
	ch <- &chanEvent{}
	close(ch)

	err = d.Run(context.Background(), ch)
	if !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want it to wrap %v", err, errBoom)
	}
	if !strings.Contains(err.Error(), "write event") {
		t.Errorf("error should name the failing stage: %v", err)
	}
	if !bad.closed {
		t.Error("writer was not closed after a write error")
	}
}

// A write error must stop the run instead of being reported once per event.
func TestDispatcherStopsAfterFirstWriteError(t *testing.T) {
	bad := &failingWriter{writeErr: errBoom}
	d, _ := NewDispatcher(output.TextEncoder{}, bad)
	ch := make(chan domain.Event, 3)
	ch <- &chanEvent{}
	ch <- &chanEvent{}
	ch <- &chanEvent{}
	close(ch)

	if err := d.Run(context.Background(), ch); !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want %v", err, errBoom)
	}
	processed, _ := d.Stats()
	if processed != 1 {
		t.Fatalf("processed = %d, want 1 (run must stop at the first write error)", processed)
	}
}

// Close errors (for example a failed flush) were also swallowed. They must be
// returned, and every writer must still be closed even if one fails.
func TestDispatcherReturnsCloseErrors(t *testing.T) {
	first := &failingWriter{closeErr: errBoom}
	second := &failingWriter{closeErr: errors.New("second failure")}
	d, _ := NewDispatcher(output.TextEncoder{}, first, second)
	ch := make(chan domain.Event, 1)
	ch <- &chanEvent{}
	close(ch)

	err := d.Run(context.Background(), ch)
	if !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want it to wrap %v", err, errBoom)
	}
	if !strings.Contains(err.Error(), "close writer") || !strings.Contains(err.Error(), "second failure") {
		t.Fatalf("Run error should join both close failures: %v", err)
	}
	if !first.closed || !second.closed {
		t.Error("every writer must be closed even when an earlier Close failed")
	}
}

// When a write fails and a later Close also fails, both errors are reported.
func TestDispatcherJoinsWriteAndCloseErrors(t *testing.T) {
	bad := &failingWriter{writeErr: errBoom, closeErr: errors.New("close failed")}
	d, _ := NewDispatcher(output.TextEncoder{}, bad)
	ch := make(chan domain.Event, 1)
	ch <- &chanEvent{}
	close(ch)

	err := d.Run(context.Background(), ch)
	if !errors.Is(err, errBoom) {
		t.Fatalf("Run error = %v, want it to wrap %v", err, errBoom)
	}
	if !strings.Contains(err.Error(), "close failed") {
		t.Fatalf("Run error should include the close failure: %v", err)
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

// A nil encoder or a nil writer in the slice used to be accepted by the
// constructor and panic later inside dispatch (nil interface call), far from
// the composition mistake that caused it. Dependencies are validated at the
// boundary instead.
func TestNewDispatcherRejectsNilDependencies(t *testing.T) {
	w := &sinkWriter{}
	if _, err := NewDispatcher(nil, w); err == nil {
		t.Error("NewDispatcher(nil encoder) should return an error")
	}
	if _, err := NewDispatcher(TextLikeEncoder{}, nil); err == nil {
		t.Error("NewDispatcher(nil writer) should return an error")
	}
	if _, err := NewDispatcher(TextLikeEncoder{}, w, nil); err == nil {
		t.Error("NewDispatcher(writer, nil) should return an error")
	}
	if _, err := NewDispatcher(TextLikeEncoder{}, w); err != nil {
		t.Errorf("valid dispatcher rejected: %v", err)
	}
}

// TextLikeEncoder is a minimal Encoder for constructor tests.
type TextLikeEncoder struct{}

func (TextLikeEncoder) Encode(domain.Event) ([]byte, error) { return []byte("x\n"), nil }
