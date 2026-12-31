package facade

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Sample is one scripted event emitted by a dry-run mock: the simulated
// process identity used for --pid/--comm filtering, plus a constructor that
// stamps the event when it is emitted.
type Sample struct {
	PID  uint32
	Comm string
	New  func(at time.Time) domain.Event
}

// MatchProcess mirrors the kernel-side skip_event filter: an exact pid match
// when wantPID is non-zero, and a comm prefix match when wantComm is set.
func MatchProcess(wantPID uint64, wantComm string, pid uint32, comm string) bool {
	if wantPID != 0 && uint64(pid) != wantPID {
		return false
	}
	if wantComm != "" && !strings.HasPrefix(comm, wantComm) {
		return false
	}
	return true
}

// Generator is the run machinery shared by every mock implementation: the
// cancellation handshake, the running flag, the ticker pacing, and closing
// the events channel exactly once when the loop ends.
//
// Before this type existed each of the six mocks carried its own copy of that
// machinery, and the copies had drifted: only gotls locked its cancel func,
// only gotls made Close stop the run, and none of them made Stop wait for
// the goroutine to exit. A mock now supplies only its script: the simulated
// process, the sample list, the pace, and optionally a filter.
type Generator struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	used    bool
	running atomic.Bool
}

// Run starts the scripted emission in a goroutine and returns immediately.
// Samples are emitted one per interval; any sample rejected by match is
// skipped (a nil match accepts every sample). The generator owns ch: it
// closes ch exactly once when the loop ends, whether the script finished,
// the context was cancelled, or Stop/Close was called. A Generator runs
// once; Run rejects a second call because closing the same channel twice
// would panic.
func (g *Generator) Run(ctx context.Context, ch chan<- domain.Event, interval time.Duration, match func(pid uint32, comm string) bool, samples []Sample) error {
	if interval <= 0 {
		return fmt.Errorf("mock generator: interval must be positive")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.used {
		return fmt.Errorf("mock generator: already started")
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	g.used = true
	g.cancel = cancel
	g.done = done
	g.running.Store(true)

	go func() {
		// Deferred calls run last-in-first-out: close the events channel
		// first, clear the running flag, release the context, and only then
		// signal done. A caller blocked in Stop therefore observes a fully
		// stopped generator the moment Stop returns.
		defer close(done)
		defer g.running.Store(false)
		defer cancel()
		defer close(ch)

		tick := time.NewTicker(interval)
		defer tick.Stop()
		for _, s := range samples {
			select {
			case <-runCtx.Done():
				return
			case <-tick.C:
			}
			if match != nil && !match(s.PID, s.Comm) {
				continue
			}
			select {
			case ch <- s.New(time.Now()):
			case <-runCtx.Done():
				return
			}
		}
	}()
	return nil
}

// Stop cancels the run and waits until the generator goroutine has exited.
// Waiting is the contract: when Stop returns, IsRunning is false, Events()
// is closed, and no goroutine of this run is left alive. The fire-and-forget
// Stop it replaced returned while the loop was still live, so a probe could
// report running, or deliver an event, after Stop had returned.
func (g *Generator) Stop(context.Context) error {
	g.mu.Lock()
	cancel, done := g.cancel, g.done
	g.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	<-done
	return nil
}

// Close is Stop: a mock owns no resources beyond its goroutine, and closing
// a mock must never leave that goroutine writing into a probe that is gone.
func (g *Generator) Close() error { return g.Stop(context.Background()) }

// IsRunning reports whether the generator goroutine is alive.
func (g *Generator) IsRunning() bool { return g.running.Load() }
