// Package gotls implements the Go-TLS capture probe (mock in Phase 2).
// Phase 5 replaces the generator with real uprobes on crypto/tls internals
// (upstream: kern/gotls_kern.c, internal/probe/gotls).
//
// Adding this module required NO framework changes — only this package and
// its register.go. That is the factory pattern paying off.
package gotls

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type Probe struct {
	name      string
	ctx       context.Context // probe context derived in Initialize
	ch        chan domain.Event
	mu        sync.Mutex
	cancel    context.CancelFunc // cancels ctx
	runCtx    context.Context    // lifetime of the active generator
	cancelRun context.CancelFunc // cancels runCtx on Stop
	started   bool
	tick      time.Duration // optional interval override for tests
}

func NewProbe() (domain.Probe, error) {
	return &Probe{name: "gotls", ch: make(chan domain.Event, 128)}, nil
}

func (p *Probe) Name() string { return p.name }

func (p *Probe) Initialize(ctx context.Context, cfg domain.Configuration) error {
	if cfg == nil {
		return fmt.Errorf("gotls probe: configuration must not be nil")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("gotls probe: invalid configuration: %w", err)
	}
	probeCtx, cancel := context.WithCancel(ctx)
	p.mu.Lock()
	if p.cancel != nil {
		p.cancel() // release the previous probe context on re-initialization
	}
	p.ctx = probeCtx
	p.cancel = cancel
	p.runCtx = nil
	p.cancelRun = nil
	p.started = false
	// Each run owns a fresh channel: mockLoop closes Events() when the run
	// ends, so reusing the old channel would panic on the next run.
	p.ch = make(chan domain.Event, 128)
	p.mu.Unlock()
	return nil
}

func (p *Probe) Start(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel == nil || p.ctx.Err() != nil {
		return fmt.Errorf("gotls probe: not initialized")
	}
	if p.started {
		return fmt.Errorf("gotls probe: already started")
	}
	// Honor both the Start context and the probe context from Initialize.
	runCtx, cancel := context.WithCancel(ctx)
	stopWatch := context.AfterFunc(p.ctx, cancel)
	finish := func() {
		stopWatch()
		cancel()
	}
	p.runCtx = runCtx
	p.cancelRun = finish
	p.started = true
	// Capture the channel for this run so a later Initialize can only swap
	// p.ch for the next run; this generator still closes its own channel.
	go p.mockLoop(runCtx, p.ch, finish, p.tick)
	return nil
}

func (p *Probe) Events() <-chan domain.Event { return p.ch }

func (p *Probe) Stop(ctx context.Context) error {
	p.mu.Lock()
	cancel, cancelRun := p.cancel, p.cancelRun
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if cancelRun != nil {
		cancelRun()
	}
	return nil
}

func (p *Probe) Close() error { return p.Stop(context.Background()) }

func (p *Probe) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.runCtx != nil && p.runCtx.Err() == nil
}

// mockLoop emits synthetic TLS plaintext records, resembling what the real
// uprobe on crypto/tls.(*Conn).write would produce. Every send selects on ctx
// so an abandoned Events() channel cannot strand this goroutine, and the
// channel is closed on every exit path.
func (p *Probe) mockLoop(ctx context.Context, ch chan<- domain.Event, cancel context.CancelFunc, tickInterval time.Duration) {
	sample := []struct{ dst, payload, direction string }{
		{"example.com:443", "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n", "out"},
		{"example.com:443", "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok", "in"},
		{"api.local:8443", "POST /v1/echo HTTP/1.1\r\nHost: api.local\r\n\r\nhello", "out"},
	}
	if tickInterval <= 0 {
		tickInterval = 400 * time.Millisecond
	}
	tick := time.NewTicker(tickInterval)
	defer tick.Stop()
	defer cancel()
	defer close(ch)
	for _, s := range sample {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			ev := &Event{
				at:        time.Now(),
				pid:       5678,
				comm:      "gotls-demo-client",
				dst:       s.dst,
				direction: s.direction,
				payload:   s.payload,
			}
			select {
			case ch <- ev:
			case <-ctx.Done():
				return
			}
		}
	}
}
