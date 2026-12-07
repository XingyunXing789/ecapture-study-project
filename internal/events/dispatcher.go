// Package events wires probes to the output pipeline.
// In upstream eCapture this role is filled by internal/events dispatcher
// reading eBPF perf/ringbuf maps; here probes push decoded events on a channel.
package events

import (
	"context"
	"fmt"
	"os"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/output"
)

// Dispatcher consumes decoded events and pushes them through the
// encoder -> writers pipeline until the context is cancelled or the
// event channel closes.
type Dispatcher struct {
	encoder output.Encoder
	writers []output.Writer
	// matcher, when non-nil, drops events it rejects before encoding.
	matcher func(domain.Event) bool
	logMu   sync.Mutex
	// stats counts processed and filtered events for the exit summary.
	processed atomic.Uint64
	dropped   atomic.Uint64
	// bySource counts events per event source (single writer: Run's goroutine).
	bySource map[string]uint64
}

func NewDispatcher(enc output.Encoder, writers ...output.Writer) (*Dispatcher, error) {
	if len(writers) == 0 {
		return nil, fmt.Errorf("dispatcher needs at least one writer")
	}
	return &Dispatcher{encoder: enc, writers: writers}, nil
}

// SetMatcher installs an event predicate. Events returning false are counted
// as dropped and never encoded.
func (d *Dispatcher) SetMatcher(fn func(domain.Event) bool) { d.matcher = fn }

// Stats returns how many events were processed and how many were filtered out.
func (d *Dispatcher) Stats() (processed, dropped uint64) {
	return d.processed.Load(), d.dropped.Load()
}

// SourceCount pairs an event source with its event count.
type SourceCount struct {
	Source string
	Count  uint64
}

// TopSources returns up to n sources ordered by descending event count.
// Safe to call after Run returns.
func (d *Dispatcher) TopSources(n int) []SourceCount {
	out := make([]SourceCount, 0, len(d.bySource))
	for src, count := range d.bySource {
		out = append(out, SourceCount{Source: src, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Source < out[j].Source
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// Run blocks until ctx is cancelled or the channel closes.
// It returns only when all writers have been closed.
func (d *Dispatcher) Run(ctx context.Context, ch <-chan domain.Event) error {
	defer d.closeWriters()
	for {
		select {
		case <-ctx.Done():
			// Drain whatever already arrived, then exit.
			for {
				select {
				case ev, ok := <-ch:
					if !ok {
						return nil
					}
					if err := d.dispatch(ev); err != nil {
						return err
					}
				default:
					return nil
				}
			}
		case ev, ok := <-ch:
			if !ok {
				return nil
			}
			if err := d.dispatch(ev); err != nil {
				return err
			}
		}
	}
}

func (d *Dispatcher) dispatch(ev domain.Event) error {
	d.processed.Add(1)
	if d.matcher != nil && !d.matcher(ev) {
		d.dropped.Add(1)
		return nil
	}
	line, err := d.encoder.Encode(ev)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	if d.bySource == nil {
		d.bySource = make(map[string]uint64)
	}
	d.bySource[ev.Source()]++
	for _, w := range d.writers {
		if err := w.Write(line); err != nil {
			d.logf("write event: %v", err)
		}
	}
	return nil
}

func (d *Dispatcher) closeWriters() {
	for _, w := range d.writers {
		if err := w.Close(); err != nil {
			d.logf("close writer: %v", err)
		}
	}
}

func (d *Dispatcher) logf(format string, args ...any) {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	fmt.Fprintf(os.Stderr, "[dispatcher] "+format+"\n", args...)
}
