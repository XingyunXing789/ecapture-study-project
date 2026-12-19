package runtime

import (
	"context"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the bash probe so the runner can construct it.
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/bash"
)

// The runner must fail before creating a probe when the config is invalid.
func TestRunnerRejectsUnknownFormat(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "nonsense"}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: io.Discard}

	err := r.Run(context.Background())
	if err == nil {
		t.Fatal("expected an error for an unknown output format")
	}
}

// The runner owns orchestration; callers only supply config and a type.
func TestRunnerNeedsNoCobra(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text", MaxEvents: 1, DryRun: true}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: io.Discard}

	// Run to completion with a one-event limit; must not panic or block.
	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// cleanupProbeType is registered only by this test file so the runner can be
// driven with a probe whose Stop/Close calls are observable.
const cleanupProbeType factory.ProbeType = "runtime-cleanup-test"

var (
	cleanupStopped atomic.Bool
	cleanupClosed  atomic.Bool
)

func init() {
	ctor := func() (domain.Probe, error) {
		return &cleanupProbe{
			ch:      make(chan domain.Event, 1),
			stopped: &cleanupStopped,
			closed:  &cleanupClosed,
		}, nil
	}
	if err := factory.RegisterProbe(cleanupProbeType, ctor); err != nil {
		panic(err)
	}
}

// failingEvent carries a value json.Marshal cannot encode, so the JSON
// encoder fails while the dispatcher consumes it and Run returns an error.
type failingEvent struct{}

func (failingEvent) Type() string           { return "failing" }
func (failingEvent) Time() time.Time        { return time.Unix(0, 0) }
func (failingEvent) Source() string         { return "test" }
func (failingEvent) String() string         { return "failing" }
func (failingEvent) Fields() map[string]any { return map[string]any{"bad": make(chan int)} }

type cleanupProbe struct {
	ch      chan domain.Event
	stopped *atomic.Bool
	closed  *atomic.Bool
}

func (p *cleanupProbe) Name() string { return "cleanup-test" }
func (p *cleanupProbe) Initialize(context.Context, domain.Configuration) error {
	return nil
}
func (p *cleanupProbe) Start(context.Context) error {
	p.ch <- failingEvent{}
	return nil
}
func (p *cleanupProbe) Events() <-chan domain.Event { return p.ch }
func (p *cleanupProbe) Stop(context.Context) error {
	p.stopped.Store(true)
	return nil
}
func (p *cleanupProbe) Close() error {
	p.closed.Store(true)
	return nil
}
func (p *cleanupProbe) IsRunning() bool { return false }

// A probe must be stopped and closed on every exit after Start, including a
// dispatcher error. Otherwise attached eBPF programs and ringbuf readers leak.
func TestRunnerCleansUpProbeOnDispatcherError(t *testing.T) {
	cleanupStopped.Store(false)
	cleanupClosed.Store(false)

	cfg := &config.CommonConfig{OutputFormat: "json"}
	r := &Runner{Cfg: cfg, Type: cleanupProbeType, Log: io.Discard}

	if err := r.Run(context.Background()); err == nil {
		t.Fatal("expected a dispatcher error from an unmarshalable event")
	}
	if !cleanupStopped.Load() {
		t.Error("probe.Stop was not called after the dispatcher failed")
	}
	if !cleanupClosed.Load() {
		t.Error("probe.Close was not called after the dispatcher failed")
	}
}

// contextProbeType is registered only by this file so the test can observe
// the context the runner hands to a probe.
const contextProbeType factory.ProbeType = "runtime-context-test"

var observedCtx = make(chan context.Context, 1)

func init() {
	ctor := func() (domain.Probe, error) {
		return &contextProbe{}, nil
	}
	if err := factory.RegisterProbe(contextProbeType, ctor); err != nil {
		panic(err)
	}
}

type contextProbe struct{}

func (p *contextProbe) Name() string { return "context-test" }
func (p *contextProbe) Initialize(ctx context.Context, _ domain.Configuration) error {
	observedCtx <- ctx
	return nil
}
func (p *contextProbe) Start(context.Context) error { return nil }
func (p *contextProbe) Events() <-chan domain.Event {
	ch := make(chan domain.Event)
	close(ch)
	return ch
}
func (p *contextProbe) Stop(context.Context) error { return nil }
func (p *contextProbe) Close() error               { return nil }
func (p *contextProbe) IsRunning() bool            { return false }

// The runner must cancel the context shared with the event-limit helper when
// it returns, otherwise a consumer that stops early leaves a sender blocked.
func TestRunnerCancelsRunContextOnReturn(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text"}
	r := &Runner{Cfg: cfg, Type: contextProbeType, Log: io.Discard}

	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	select {
	case ctx := <-observedCtx:
		if ctx.Err() == nil {
			t.Fatal("runner did not cancel the context passed to the probe")
		}
	default:
		t.Fatal("probe was never initialized")
	}
}
