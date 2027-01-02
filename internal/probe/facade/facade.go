// Package facade holds the probe lifecycle shared by the mock/eBPF probe
// pairs (bash, zsh, tls, redis, mysql, gotls), plus the mock generator those
// probes script their dry-run output with.
//
// Before this package existed, each of those probes carried its own copy of
// the same ~110-line facade: channel-per-run, context cancellation on
// Stop/re-Initialize, the Initialize/Start error guards. The copies had
// already drifted (buffer sizes, a mutex present in some probes and not
// others), so a lifecycle fix applied to one probe silently skipped the
// others. The facade keeps the lifecycle in one place; a probe package now
// only supplies a Spec: its name, channel buffer, and a constructor that
// picks the mock or the eBPF implementation.
package facade

import (
	"context"
	"errors"
	"fmt"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// DryRunConfig lets the facade choose the mock implementation without
// importing internal/config. Probe packages alias this name so their mock and
// eBPF files can keep asserting on it.
type DryRunConfig interface {
	GetDryRun() bool
}

// ProcessFilter lets probe implementations read --pid/--comm without
// importing internal/config.
type ProcessFilter interface {
	GetPid() uint64
	GetComm() string
}

// Impl is the per-platform capture engine behind a facade: the eBPF
// implementation on Linux or its non-Linux stub.
type Impl interface {
	Configure(cfg domain.Configuration)
	Start(ctx context.Context, ch chan<- domain.Event) error
	Stop(ctx context.Context) error
	Close() error
	IsRunning() bool
}

// Spec describes one probe module to the shared facade.
type Spec struct {
	// Name is the probe identifier used in errors, e.g. "bash".
	Name string
	// Buffer is the capacity of the per-run Events() channel.
	Buffer int
	// NewImpl returns a fresh implementation for the run. dryRun is true
	// when the configuration asks for the mock capture.
	NewImpl func(dryRun bool) Impl
}

// state is the explicit lifecycle position of a probe. The lifecycle used to
// be encoded in two booleans (impl != nil, started), which could not tell
// "running" apart from "stopped" or "closed": Start after Stop reported
// "already started", and Start after Close called into a released Impl.
type state uint8

const (
	stateNew state = iota
	stateReady
	stateRunning
	stateStopped
	stateClosed
)

// Probe is the reusable probe facade. A probe instance is reusable: every
// Initialize starts a new run with a fresh Events() channel because the
// previous generator closed the old one.
type Probe struct {
	spec Spec
	ch   chan domain.Event
	impl Impl
	// ctx is the probe-scoped context created by Initialize; cancel stops it.
	// Start derives each run's context from Start's ctx and cancels it when
	// this probe context ends, so Stop and a re-Initialize reach the generator
	// even if an Impl forgets to wire Stop to its own context.
	ctx     context.Context
	cancel  context.CancelCauseFunc
	stopRun func()
	state   state
}

// New validates the spec and returns a probe ready to be registered in the
// factory.
func New(spec Spec) (*Probe, error) {
	if spec.Name == "" {
		return nil, fmt.Errorf("probe facade: Name must not be empty")
	}
	if spec.Buffer <= 0 {
		return nil, fmt.Errorf("probe facade: %s: Buffer must be positive", spec.Name)
	}
	if spec.NewImpl == nil {
		return nil, fmt.Errorf("probe facade: %s: NewImpl must not be nil", spec.Name)
	}
	return &Probe{spec: spec, ch: make(chan domain.Event, spec.Buffer)}, nil
}

func (p *Probe) Name() string { return p.spec.Name }

func (p *Probe) Initialize(ctx context.Context, cfg domain.Configuration) error {
	if cfg == nil {
		return fmt.Errorf("%s probe: configuration must not be nil", p.spec.Name)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("%s probe: invalid configuration: %w", p.spec.Name, err)
	}
	// Re-initializing while a previous run is still alive must release that
	// run first: its Impl is about to be replaced and would otherwise leak
	// (and its generator would keep sending into an orphaned channel).
	if p.impl != nil {
		if err := p.impl.Stop(context.Background()); err != nil {
			return fmt.Errorf("%s probe: re-initialize: stop previous run: %w", p.spec.Name, err)
		}
		if err := p.impl.Close(); err != nil {
			return fmt.Errorf("%s probe: re-initialize: close previous run: %w", p.spec.Name, err)
		}
		p.impl = nil
	}
	if p.cancel != nil {
		p.cancel(fmt.Errorf("%s probe: re-initialized", p.spec.Name))
	}
	if p.stopRun != nil {
		p.stopRun()
		p.stopRun = nil
	}
	// Each run owns a fresh channel: the generator of the previous run closed
	// the old one, so reusing it would panic on the next send or close.
	p.ch = make(chan domain.Event, p.spec.Buffer)

	dryRun := false
	if dr, ok := cfg.(DryRunConfig); ok {
		dryRun = dr.GetDryRun()
	}
	impl := p.spec.NewImpl(dryRun)
	if impl == nil {
		// New validated NewImpl itself, but the constructor can still return
		// nil (for example a build with no implementation). Without this
		// guard Configure panics on the nil interface.
		p.state = stateNew
		return fmt.Errorf("%s probe: NewImpl returned nil", p.spec.Name)
	}
	impl.Configure(cfg)
	p.impl = impl
	p.ctx, p.cancel = context.WithCancelCause(ctx)
	p.state = stateReady
	return nil
}

func (p *Probe) Start(ctx context.Context) error {
	switch p.state {
	case stateNew:
		return fmt.Errorf("%s probe: not initialized", p.spec.Name)
	case stateRunning:
		return fmt.Errorf("%s probe: already started", p.spec.Name)
	case stateStopped:
		return fmt.Errorf("%s probe: stopped; call Initialize before starting again", p.spec.Name)
	case stateClosed:
		return fmt.Errorf("%s probe: closed; call Initialize before starting again", p.spec.Name)
	}
	// The run context follows both Start's ctx (caller cancellation) and the
	// probe ctx from Initialize (Stop / re-Initialize). Without the second
	// link, the CancelCauseFunc stored by Initialize had no listener at all:
	// Stop only worked because each Impl happened to cancel its own context.
	runCtx, cancelRun := context.WithCancel(ctx)
	stopWatch := context.AfterFunc(p.ctx, cancelRun)
	finish := func() {
		stopWatch()
		cancelRun()
	}
	if err := p.impl.Start(runCtx, p.ch); err != nil {
		finish()
		return err
	}
	p.stopRun = finish
	p.state = stateRunning
	return nil
}

func (p *Probe) Events() <-chan domain.Event { return p.ch }

// Stop cancels the run context, releases the context watch, and delegates to
// Impl.Stop. It is safe before Initialize, after a failed Initialize, and
// more than once; a stopped probe must be Initialize'd again before Start.
func (p *Probe) Stop(ctx context.Context) error {
	if p.cancel != nil {
		p.cancel(fmt.Errorf("%s probe: stopped", p.spec.Name))
	}
	if p.stopRun != nil {
		p.stopRun()
		p.stopRun = nil
	}
	if p.impl == nil {
		return nil
	}
	if p.state == stateRunning || p.state == stateReady {
		p.state = stateStopped
	}
	return p.impl.Stop(ctx)
}

// Close releases the probe. Closing a running probe stops its run first:
// releasing an Impl's resources while its generator still writes into
// Events() is a use-after-close (and with real eBPF objects it would use
// unloaded maps). Close also cancels the probe context created by Initialize,
// even when Start was never called: that context belongs to the run, not to
// the parent context, so leaving it live strands AfterFunc watches after the
// probe is gone. Close is idempotent and releases the Impl exactly once;
// a closed probe must be Initialize'd again before Start.
func (p *Probe) Close() error {
	var errs []error
	if p.state == stateRunning {
		if err := p.Stop(context.Background()); err != nil {
			errs = append(errs, fmt.Errorf("%s probe: close: stop run: %w", p.spec.Name, err))
		}
	} else if p.cancel != nil {
		// Stop already cancels p.ctx for a running or stopped probe. A probe
		// closed directly from Ready has no run yet, so Close is the last
		// owner of the context Initialize created.
		p.cancel(fmt.Errorf("%s probe: closed", p.spec.Name))
	}
	if p.stopRun != nil {
		p.stopRun()
		p.stopRun = nil
	}
	p.cancel = nil
	p.ctx = nil
	if p.impl == nil {
		if p.state != stateNew {
			p.state = stateClosed
		}
		return errors.Join(errs...)
	}
	impl := p.impl
	p.impl = nil
	p.state = stateClosed
	if err := impl.Close(); err != nil {
		errs = append(errs, fmt.Errorf("%s probe: close: %w", p.spec.Name, err))
	}
	return errors.Join(errs...)
}

func (p *Probe) IsRunning() bool {
	return p.state == stateRunning && p.impl != nil && p.impl.IsRunning()
}

// Compile-time proof that the facade satisfies the probe contract.
var _ domain.Probe = (*Probe)(nil)
