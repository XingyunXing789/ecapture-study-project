package facade

import (
	"context"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type fakeEvent struct{}

// Compile-time interface check: the events channel carries domain.Event, and
// this also marks the fakeEvent method set as used for the unused linter.
var _ domain.Event = fakeEvent{}

func (fakeEvent) Type() string           { return "fake" }
func (fakeEvent) Time() time.Time        { return time.Unix(0, 0) }
func (fakeEvent) Source() string         { return "fake" }
func (fakeEvent) String() string         { return "fake" }
func (fakeEvent) Fields() map[string]any { return nil }

// reader goroutine that exits like the real one: it waits for cancellation,
// takes a while to actually exit, then runs the finish handshake.
func spawnFakeReader(rs *RunState, runCtx context.Context, ch chan domain.Event) <-chan struct{} {
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		<-runCtx.Done()
		time.Sleep(20 * time.Millisecond) // exiting is never instantaneous
		rs.Finish(ch)
	}()
	return exited
}

// Stop must cancel, then wait: when it returns the reader is gone, the
// running flag is false and Events() is closed. The 0.14.24-and-earlier
// bash/zsh/tls/mysql/redis Stop only called cancel and returned, so
// IsRunning could stay true indefinitely (ringbuf.Read does not wake on
// cancellation) — the same defect hello already outgrew in 0.14.24.
func TestRunStateStopWaitsForReaderExit(t *testing.T) {
	var rs RunState
	ch := make(chan domain.Event, 1)
	runCtx := rs.Begin(context.Background())
	readerExited := spawnFakeReader(&rs, runCtx, ch)

	stopped := make(chan struct{})
	go func() {
		rs.Stop(nil)
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("stop did not return after the reader exited")
	}
	select {
	case <-readerExited:
	case <-time.After(time.Second):
		t.Fatal("reader outlived stop")
	}
	if rs.IsRunning() {
		t.Error("RunState still reports running after stop returned")
	}
	select {
	case _, ok := <-ch:
		if ok {
			t.Error("event delivered after the run finished")
		}
	default:
		t.Fatal("Events channel was not closed by the exit handshake")
	}
}

// A reader parked in a kernel read does not observe context cancellation:
// stop's unblock hook (closing the ringbuf reader) must release it, or stop
// would hang on a quiet machine where no event ever arrives.
func TestRunStateStopUnblocksParkedReader(t *testing.T) {
	var rs RunState
	ch := make(chan domain.Event, 1)
	rs.Begin(context.Background())

	parked := make(chan struct{})
	unblocked := make(chan struct{})
	go func() {
		<-parked
		<-unblocked // simulates ringbuf.Read waking on reader Close
		rs.Finish(ch)
	}()
	close(parked)

	done := make(chan struct{})
	go func() {
		rs.Stop(func() { close(unblocked) })
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stop hung: the unblock hook did not release the parked reader")
	}
}

// Without an unblock hook and a parked reader, a stop on a machine with no
// events would wait forever; with the hook it returns promptly.
func TestRunStateStopTimesOutWithoutUnblock(t *testing.T) {
	var rs RunState
	ch := make(chan domain.Event, 1)
	rs.Begin(context.Background())

	// Reader parked in "Read": the park channel is never closed, so the
	// reader cannot exit and stop must honestly keep waiting.
	parked := make(chan struct{})
	go func() {
		<-parked
		rs.Finish(ch)
	}()

	done := make(chan struct{})
	go func() {
		rs.Stop(nil) // no unblock: the parked reader never wakes
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("stop returned although the parked reader was never unblocked")
	case <-time.After(200 * time.Millisecond):
		// Expected: stop is still waiting. The reader cannot exit, so a
		// synchronous Stop honestly reports that by not returning.
	}
}

// stop is a no-op before the first begin and safe to call more than once.
func TestRunStateStopIsNoopAndIdempotent(t *testing.T) {
	var rs RunState
	rs.Stop(nil) // before any run: must not panic or block
	if rs.IsRunning() {
		t.Error("fresh RunState reports running")
	}

	ch := make(chan domain.Event, 1)
	runCtx := rs.Begin(context.Background())
	go func() {
		<-runCtx.Done()
		rs.Finish(ch)
	}()
	rs.Stop(nil)
	rs.Stop(nil) // second stop: the done channel is already closed
	if rs.IsRunning() {
		t.Error("RunState reports running after two stops")
	}
}

// Each run gets its own handshake state, so a stopped run can be followed by
// a fresh one — the facade re-Initialize path depends on this.
func TestRunStateBeginAfterStopStartsFreshRun(t *testing.T) {
	var rs RunState
	ch1 := make(chan domain.Event, 1)
	ctx1 := rs.Begin(context.Background())
	go func() {
		<-ctx1.Done()
		rs.Finish(ch1)
	}()
	rs.Stop(nil)

	ctx2 := rs.Begin(context.Background())
	if !rs.IsRunning() {
		t.Fatal("second begin does not report running")
	}
	ch2 := make(chan domain.Event, 1)
	go func() {
		<-ctx2.Done()
		rs.Finish(ch2)
	}()
	rs.Stop(nil)

	select {
	case _, ok := <-ch1:
		if ok {
			t.Error("first run's Events channel still open")
		}
	default:
		t.Fatal("first run's Events channel was not closed")
	}
	select {
	case _, ok := <-ch2:
		if ok {
			t.Error("second run's Events channel still open")
		}
	default:
		t.Fatal("second run's Events channel was not closed")
	}
}

// Finish must be race-free against IsRunning: the reader goroutine flips the
// flag while any caller may poll it. Run under -race in CI.
func TestRunStateIsRunningRacesWithFinish(t *testing.T) {
	var rs RunState
	ch := make(chan domain.Event, 1)
	runCtx := rs.Begin(context.Background())
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		<-runCtx.Done()
		for i := 0; i < 50; i++ {
			_ = rs.IsRunning() // poll while the reader is exiting
		}
		rs.Finish(ch)
	}()
	rs.Stop(nil)
	<-exited
	if rs.IsRunning() {
		t.Error("RunState reports running after finish")
	}
}
