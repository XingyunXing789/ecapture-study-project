package facade

import (
	"context"
	"sync"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// RunState coordinates one reader goroutine owned by a kernel (eBPF) probe
// implementation. It is platform neutral, so its exit handshake is fully
// testable on any OS; the Linux implementations park a real ringbuf reader
// inside it.
//
// Provenance: hello needed this handshake in 0.14.24 and carried it as a
// package-local runState. The audit for 0.14.25 found the identical defect in
// the other five kernel probes (bash, zsh, tls, mysql, redis): their Stop
// only cancelled a context, and ringbuf.Reader.Read does not wake up on
// context cancellation — so Stop returned while the reader stayed parked
// (and IsRunning stayed true) until the next event happened to arrive on a
// quiet machine. Events() also never closed, and the running flag was a
// plain bool raced between the reader goroutine and IsRunning. The handshake
// therefore moved here, next to the mock generator's equivalent, so one
// tested implementation serves all six kernel probes.
type RunState struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	running bool
}

// Begin starts one run: it derives a cancellable context and arms the exit
// handshake. Call it immediately before spawning the reader goroutine — a
// Start that fails before Begin leaves no run behind to stop.
func (r *RunState) Begin(ctx context.Context) context.Context {
	runCtx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	r.cancel = cancel
	r.done = make(chan struct{})
	r.running = true
	r.mu.Unlock()
	return runCtx
}

// Finish records the reader's exit. Deferred by the reader goroutine: it
// closes Events() first (so consumers wake up), then flips the running flag,
// and closes done last — releasing a Stop that is waiting for the exit.
func (r *RunState) Finish(ch chan<- domain.Event) {
	close(ch)
	r.mu.Lock()
	r.running = false
	done := r.done
	r.mu.Unlock()
	close(done)
}

// Stop cancels the run and waits for the reader to exit. unblock wakes a
// reader parked inside a kernel read (ringbuf.Read does not observe context
// cancellation; implementations pass a closure that closes the reader).
// Stop is a no-op before the first Begin and safe to call more than once;
// when it returns, the reader is gone and Events() is closed, so Stop means
// stopped — the same contract the mock probes already satisfy.
func (r *RunState) Stop(unblock func()) {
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

// IsRunning reports whether a started run has not finished yet. The mutex
// makes it safe to call concurrently with the reader goroutine's Finish.
func (r *RunState) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}
