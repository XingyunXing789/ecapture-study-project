// runState coordinates hello's single reader goroutine. It is platform
// neutral so its exit handshake can be tested on any OS; the Linux
// implementation (impl_linux.go) parks a real ringbuf reader inside it.
package hello

import (
	"context"
	"sync"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// runState coordinates one run of hello's reader goroutine.
//
// The eBPF reader parks inside ringbuf.Reader.Read, which does not wake up
// on context cancellation: cancelling the context alone can leave the
// goroutine blocked forever — and IsRunning true — until the next execve
// happens to arrive on a quiet machine. stop() therefore cancels, runs an
// unblock hook that closes the reader, and waits for a done channel the
// reader closes last on exit: the same cancel-then-wait handshake the mock
// generator uses in internal/probe/facade, plus the unblock hook a kernel
// reader needs and a pure generator does not.
type runState struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	running bool
}

// begin starts one run: it derives a cancellable context and arms the exit
// handshake. Call it immediately before spawning the reader goroutine —
// a Start that fails before begin leaves no run behind to stop.
func (r *runState) begin(ctx context.Context) context.Context {
	runCtx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	r.cancel = cancel
	r.done = make(chan struct{})
	r.running = true
	r.mu.Unlock()
	return runCtx
}

// finish records the reader's exit. Deferred by the reader goroutine: it
// closes Events() first (so consumers wake up), then flips the running flag,
// and closes done last — releasing a stop() that is waiting for the exit.
func (r *runState) finish(ch chan<- domain.Event) {
	close(ch)
	r.mu.Lock()
	r.running = false
	done := r.done
	r.mu.Unlock()
	close(done)
}

// stop cancels the run and waits for the reader to exit. unblock wakes a
// reader parked inside a kernel read (ringbuf.Read does not observe context
// cancellation). stop is a no-op before the first begin and safe to call
// more than once; when it returns, the reader is gone and Events() is
// closed, so Stop means stopped — the contract shared with the mock probes.
func (r *runState) stop(unblock func()) {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	if unblock != nil {
		unblock()
	}
	<-done
}

func (r *runState) isRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}
