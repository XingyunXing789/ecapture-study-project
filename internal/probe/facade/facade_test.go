package facade

import (
	"context"
	"errors"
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
	ctx            context.Context
	stopCalls      int
	closeCalls     int
	closeWhileLive bool
}

func (c *ctxImpl) Configure(domain.Configuration) {}

func (c *ctxImpl) Start(ctx context.Context, _ chan<- domain.Event) error {
	c.ctx = ctx
	return nil
}

func (c *ctxImpl) Stop(context.Context) error { c.stopCalls++; return nil }
func (c *ctxImpl) Close() error {
	c.closeCalls++
	c.closeWhileLive = c.ctx != nil && c.ctx.Err() == nil
	return nil
}
func (c *ctxImpl) IsRunning() bool { return c.ctx != nil && c.ctx.Err() == nil }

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

// A probe that was started and then closed must cancel its run context and
// call Impl.Stop before Impl.Close. Releasing an Impl's resources while its
// run is still alive is a use-after-close; before 0.14.23 Close only called
// Impl.Close and left the run going.
func TestCloseStopsRunningProbeBeforeReleasingImpl(t *testing.T) {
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
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-impl.ctx.Done():
	default:
		t.Fatal("Close on a running probe did not cancel the run context")
	}
	if impl.stopCalls == 0 {
		t.Error("Close did not call Impl.Stop before Impl.Close")
	}
	if impl.closeCalls != 1 {
		t.Errorf("Impl.Close calls = %d, want 1", impl.closeCalls)
	}
	if impl.closeWhileLive {
		t.Error("Impl.Close ran while its run context was still live: stop must come before close")
	}
	if p.IsRunning() {
		t.Error("probe still reports running after Close")
	}
}

// Stop and Close are idempotent, and a closed probe releases its Impl once:
// a second Close must not call Impl.Close again.
func TestCloseIsIdempotentAndReleasesImplOnce(t *testing.T) {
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
	if err := p.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("Stop after Close: %v", err)
	}
	if impl.closeCalls != 1 {
		t.Errorf("Impl.Close calls = %d, want 1 (Close must release the Impl only once)", impl.closeCalls)
	}
}

// Start has to distinguish the states a probe can be in. Previously the
// lifecycle was two booleans (impl, started), so a Start after Stop reported
// "already started" and a Start after Close called into a released Impl.
func TestStartAfterStopOrCloseNamesTheState(t *testing.T) {
	p, err := New(Spec{
		Name:    "x",
		Buffer:  1,
		NewImpl: func(bool) Impl { return &ctxImpl{} },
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
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := p.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Start after Stop = %v, want an error naming the stopped state", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := p.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("Start after Close = %v, want an error naming the closed state", err)
	}
	// A closed probe can be re-initialized and started again.
	if err := p.Initialize(context.Background(), stubConfig{}); err != nil {
		t.Fatalf("Initialize after Close: %v", err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start after re-Initialize: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("final Close: %v", err)
	}
}

// NewImpl is a user-supplied constructor: it can return nil (for example a
// build without a platform implementation). Initialize used to call
// Configure on that nil interface and panic; it must return an error instead.
func TestInitializeRejectsNilImplementation(t *testing.T) {
	p, err := New(Spec{
		Name:    "x",
		Buffer:  1,
		NewImpl: func(bool) Impl { return nil },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var initErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Initialize panicked when NewImpl returned nil: %v", r)
			}
		}()
		initErr = p.Initialize(context.Background(), stubConfig{})
	}()
	if initErr == nil {
		t.Fatal("Initialize accepted a nil Impl")
	}
	if err := p.Start(context.Background()); err == nil {
		t.Fatal("Start after a failed Initialize should fail")
	}
	if err := p.Stop(context.Background()); err != nil {
		t.Fatalf("Stop after failed Initialize: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close after failed Initialize: %v", err)
	}
}

// errImpl fails both Stop and Close so the Close path can be checked for
// error joining: a Close that hides either failure would report success while
// the run failed to stop or the Impl failed to release its resources.
type errImpl struct {
	ctx      context.Context
	stopErr  error
	closeErr error
}

func (e *errImpl) Configure(domain.Configuration) {}
func (e *errImpl) Start(ctx context.Context, _ chan<- domain.Event) error {
	e.ctx = ctx
	return nil
}
func (e *errImpl) Stop(context.Context) error { return e.stopErr }
func (e *errImpl) Close() error               { return e.closeErr }
func (e *errImpl) IsRunning() bool            { return e.ctx != nil && e.ctx.Err() == nil }

func TestCloseOnRunningProbeJoinsStopAndCloseErrors(t *testing.T) {
	stopErr := errors.New("stop failed")
	closeErr := errors.New("close failed")
	var impl *errImpl
	p, err := New(Spec{
		Name:   "x",
		Buffer: 1,
		NewImpl: func(bool) Impl {
			impl = &errImpl{stopErr: stopErr, closeErr: closeErr}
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
	err = p.Close()
	if !errors.Is(err, stopErr) || !errors.Is(err, closeErr) {
		t.Fatalf("Close error = %v, want it to join both stop and close failures", err)
	}
	if impl.ctx.Err() == nil {
		t.Error("Close did not cancel the run context when Impl.Stop failed")
	}
	// Even though Stop and Close failed, the Impl was released and a second
	// Close must not report the same failures again.
	if err := p.Close(); err != nil {
		t.Errorf("second Close = %v, want nil (Impl already released)", err)
	}
}

// Close after Initialize but before Start must still cancel the probe context
// that Initialize created. Start was the only place that linked a run context
// to that cancel handle, so closing a Ready probe left p.ctx alive until the
// parent context ended (forever for context.Background()) and kept any
// context.AfterFunc watches on it armed. Close owns every resource Initialize
// acquired, not only the Impl.
func TestCloseCancelsProbeContextWhenNeverStarted(t *testing.T) {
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
	// A long-lived parent is the realistic case: an embedded runner or a test
	// calling Initialize(context.Background()) would never release p.ctx on
	// its own once the probe is closed.
	if err := p.Initialize(context.Background(), stubConfig{}); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	probeCtx := p.ctx
	if probeCtx == nil || probeCtx.Err() != nil {
		t.Fatal("probe context should be live after Initialize")
	}
	watchFired := make(chan struct{})
	stopWatch := context.AfterFunc(probeCtx, func() { close(watchFired) })
	defer stopWatch()

	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-watchFired:
	case <-time.After(2 * time.Second):
		t.Error("Close on a Ready probe did not cancel the probe context from Initialize")
	}
	if probeCtx.Err() == nil {
		t.Error("probe context from Initialize is still live after Close")
	}
	if impl.closeCalls != 1 {
		t.Errorf("Impl.Close calls = %d, want 1", impl.closeCalls)
	}
	if err := p.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
	if impl.closeCalls != 1 {
		t.Errorf("Impl.Close calls after second Close = %d, want 1", impl.closeCalls)
	}
}
