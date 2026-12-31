package facade

import (
	"context"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type tickEvent struct {
	at   time.Time
	note string
}

func (e *tickEvent) Type() string           { return "tick" }
func (e *tickEvent) Time() time.Time        { return e.at }
func (e *tickEvent) Source() string         { return "mock" }
func (e *tickEvent) String() string         { return e.note }
func (e *tickEvent) Fields() map[string]any { return map[string]any{"note": e.note} }

func sampleList(notes ...string) []Sample {
	out := make([]Sample, len(notes))
	for i, note := range notes {
		note := note
		out[i] = Sample{
			PID:  7,
			Comm: "mock",
			New:  func(at time.Time) domain.Event { return &tickEvent{at: at, note: note} },
		}
	}
	return out
}

// Stop must not return until the generator goroutine has exited. The old
// mock Stop only called cancel and returned, so a probe could still report
// running (or deliver an event) after Stop returned. The generator is parked
// on an unbuffered send with no reader here: the slowest possible exit.
func TestGeneratorStopWaitsForLoopToExit(t *testing.T) {
	var g Generator
	ch := make(chan domain.Event)
	if err := g.Run(context.Background(), ch, time.Millisecond, nil, sampleList("blocked")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	// Wait until the loop has reached the send and is blocked on it.
	time.Sleep(30 * time.Millisecond)
	if !g.IsRunning() {
		t.Fatal("generator should be running while blocked on send")
	}
	if err := g.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if g.IsRunning() {
		t.Error("IsRunning is true immediately after Stop returned")
	}
	select {
	case _, ok := <-ch:
		if ok {
			t.Error("generator delivered an event after Stop returned")
		}
	default:
		t.Error("Events channel is still open after Stop returned")
	}
	// Stop stays harmless afterwards (facade calls it on Close too).
	if err := g.Stop(context.Background()); err != nil {
		t.Errorf("second Stop: %v", err)
	}
}

// A mock owns its channel: after the script is exhausted the channel closes
// without anyone calling Stop.
func TestGeneratorClosesChannelWhenScriptEnds(t *testing.T) {
	var g Generator
	ch := make(chan domain.Event, 8)
	if err := g.Run(context.Background(), ch, time.Millisecond, nil, sampleList("a", "b")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var got []string
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				if len(got) != 2 || got[0] != "a" || got[1] != "b" {
					t.Fatalf("emitted %v, want [a b]", got)
				}
				if g.IsRunning() {
					t.Fatal("generator still running after its script ended")
				}
				return
			}
			got = append(got, ev.String())
		case <-deadline:
			t.Fatalf("timed out; got %v, channel still open", got)
		}
	}
}

// The match predicate mirrors the kernel filter: a rejected sample is skipped
// without consuming its event, and a nil predicate accepts everything.
func TestGeneratorFilterSkipsSamples(t *testing.T) {
	var g Generator
	ch := make(chan domain.Event, 8)
	match := func(pid uint32, comm string) bool {
		return MatchProcess(7, "mo", pid, comm)
	}
	samples := []Sample{
		{PID: 1, Comm: "other", New: func(time.Time) domain.Event { return &tickEvent{note: "wrong-pid"} }},
		{PID: 7, Comm: "mock", New: func(time.Time) domain.Event { return &tickEvent{note: "keep"} }},
	}
	if err := g.Run(context.Background(), ch, time.Millisecond, match, samples); err != nil {
		t.Fatalf("Run: %v", err)
	}
	var got []string
	for ev := range ch {
		got = append(got, ev.String())
	}
	if len(got) != 1 || got[0] != "keep" {
		t.Fatalf("emitted %v, want only [keep]", got)
	}
	if !MatchProcess(7, "mock", 7, "mock") || MatchProcess(7, "mock", 8, "mock") ||
		!MatchProcess(0, "mo", 1, "mock") || MatchProcess(0, "mo", 1, "nope") {
		t.Fatal("MatchProcess does not implement exact pid + comm prefix matching")
	}
}

// A Generator runs once: the second Run would close the same events channel
// again, so it must be rejected before any goroutine starts.
func TestGeneratorRejectsInvalidRuns(t *testing.T) {
	var g Generator
	ch := make(chan domain.Event, 1)
	if err := g.Run(context.Background(), ch, 0, nil, nil); err == nil {
		t.Fatal("Run accepted a non-positive interval")
	}
	if err := g.Run(context.Background(), ch, time.Millisecond, nil, sampleList("x")); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if err := g.Run(context.Background(), ch, time.Millisecond, nil, sampleList("y")); err == nil {
		t.Fatal("second Run accepted: it would close the same channel twice")
	}
	_ = g.Stop(context.Background())
	// Stop before any Run is a safe no-op (the facade calls impl.Stop on a
	// freshly initialized probe that was never started).
	var fresh Generator
	if err := fresh.Stop(context.Background()); err != nil {
		t.Fatalf("Stop before Run: %v", err)
	}
	if fresh.IsRunning() {
		t.Fatal("never-started generator reports running")
	}
}

// A new Generator is zero-value usable and reports not running.
func TestGeneratorZeroValue(t *testing.T) {
	var g Generator
	if g.IsRunning() {
		t.Fatal("zero Generator reports running")
	}
	if err := g.Close(); err != nil {
		t.Fatalf("Close on zero Generator: %v", err)
	}
	if err := g.Stop(context.Background()); err != nil {
		t.Fatalf("Stop on zero Generator: %v", err)
	}
}
