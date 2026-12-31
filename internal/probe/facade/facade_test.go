package facade

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type stubImpl struct {
	configured bool
	started    bool
	stopped    bool
	closed     bool
	run        bool
}

func (s *stubImpl) Configure(domain.Configuration) { s.configured = true }
func (s *stubImpl) Start(context.Context, chan<- domain.Event) error {
	s.started = true
	s.run = true
	return nil
}
func (s *stubImpl) Stop(context.Context) error { s.stopped = true; s.run = false; return nil }
func (s *stubImpl) Close() error               { s.closed = true; return nil }
func (s *stubImpl) IsRunning() bool            { return s.run }

type stubConfig struct {
	dryRun  bool
	invalid bool
}

func (c stubConfig) Validate() error {
	if c.invalid {
		return context.Canceled // any error marks the config invalid
	}
	return nil
}
func (c stubConfig) GetDebug() bool  { return false }
func (c stubConfig) GetDryRun() bool { return c.dryRun }

// New must reject an incomplete Spec with an error instead of building a
// facade that panics or misbehaves later during Initialize/Start.
func TestNewValidatesSpec(t *testing.T) {
	cases := []struct {
		name string
		spec Spec
		want string
	}{
		{"empty name", Spec{Buffer: 1, NewImpl: func(bool) Impl { return &stubImpl{} }}, "Name"},
		{"zero buffer", Spec{Name: "x", NewImpl: func(bool) Impl { return &stubImpl{} }}, "Buffer"},
		{"negative buffer", Spec{Name: "x", Buffer: -1, NewImpl: func(bool) Impl { return &stubImpl{} }}, "Buffer"},
		{"nil constructor", Spec{Name: "x", Buffer: 1}, "NewImpl"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := New(tc.spec); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("New error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
	if _, err := New(Spec{Name: "x", Buffer: 1, NewImpl: func(bool) Impl { return &stubImpl{} }}); err != nil {
		t.Fatalf("valid spec rejected: %v", err)
	}
}

// The facade is the single place that picks mock vs eBPF from the config's
// GetDryRun, configures the implementation and owns the lifecycle calls.
func TestFacadeLifecycle(t *testing.T) {
	var gotDryRun *bool
	p, err := New(Spec{
		Name:   "x",
		Buffer: 4,
		NewImpl: func(dryRun bool) Impl {
			gotDryRun = &dryRun
			return &stubImpl{}
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := p.Start(context.Background()); err == nil {
		t.Fatal("Start before Initialize should fail")
	}
	if err := p.Initialize(context.Background(), stubConfig{invalid: true}); err == nil {
		t.Fatal("Initialize should reject an invalid configuration")
	}
	if err := p.Initialize(context.Background(), stubConfig{dryRun: true}); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if gotDryRun == nil || !*gotDryRun {
		t.Fatal("NewImpl should be called with dryRun=true")
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := p.Start(context.Background()); err == nil {
		t.Fatal("second Start should fail")
	}
	if !p.IsRunning() {
		t.Fatal("IsRunning should report true after Start")
	}
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if p.IsRunning() {
		t.Fatal("IsRunning should report false after Stop")
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// ctxImpl deliberately ignores Stop and never cancels its own context, so the
// only way its run context can end is the facade cancelling it. That is the
// point: Impl is a probe-specific file and may forget; the facade owns the
// cancellation contract.
type ctxImpl struct {
	ctx        context.Context
	stopCalls  int
	closeCalls int
}

func (c *ctxImpl) Configure(domain.Configuration) {}

func (c *ctxImpl) Start(ctx context.Context, _ chan<- domain.Event) error {
	c.ctx = ctx
	return nil
}

func (c *ctxImpl) Stop(context.Context) error { c.stopCalls++; return nil }
func (c *ctxImpl) Close() error               { c.closeCalls++; return nil }
func (c *ctxImpl) IsRunning() bool            { return c.ctx != nil && c.ctx.Err() == nil }

// Stop must cancel the context handed to Impl.Start. Previously the
// CancelCauseFunc created in Initialize was stored in a field nobody read:
// the derived context was discarded, and Start passed only its own ctx to the
// implementation. Stop appeared to work only because every mock happened to
// cancel an internal context from Impl.Stop.
func TestStopCancelsRunContextPassedToImpl(t *testing.T) {
	var impl *ctxImpl
	p, err := New(Spec{
		Name:   "x",
		Buffer: 1,
		NewImpl: func(bool) Impl {
			impl = &ctxImpl{}
			return impl
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := p.Initialize(context.Background(), stubConfig{}); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if impl.ctx == nil || impl.ctx.Err() != nil {
		t.Fatal("run context should be live after Start")
	}
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	select {
	case <-impl.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not cancel the context passed to Impl.Start")
	}
}

// Re-initializing while a previous run is alive must release that run: stop
// its context and release its Impl, not just overwrite the pointer and leak
// both the goroutine and any kernel resources it holds.
func TestReInitializeReleasesPreviousImplAndRun(t *testing.T) {
	var impls []*ctxImpl
	p, err := New(Spec{
		Name:   "x",
		Buffer: 1,
		NewImpl: func(bool) Impl {
			c := &ctxImpl{}
			impls = append(impls, c)
			return c
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := p.Initialize(context.Background(), stubConfig{}); err != nil {
		t.Fatalf("first Initialize: %v", err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	old := impls[0]

	if err := p.Initialize(context.Background(), stubConfig{}); err != nil {
		t.Fatalf("second Initialize: %v", err)
	}
	if old.stopCalls == 0 || old.closeCalls == 0 {
		t.Fatalf("re-Initialize must Stop and Close the previous Impl, got stop=%d close=%d",
			old.stopCalls, old.closeCalls)
	}
	select {
	case <-old.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("re-Initialize did not cancel the previous run context")
	}
	// The new run is not started yet, and the old one must not be running.
	if p.IsRunning() {
		t.Fatal("probe should not report running before Start")
	}
}
