// Package events wires probes to the output pipeline.
// In upstream eCapture this role is filled by internal/events dispatcher
// reading eBPF perf/ringbuf maps; here probes push decoded events on a channel.
package events

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/output"
)

// Dispatcher consumes decoded events and pushes them through the
// encoder -> writers pipeline until the context is cancelled or the
// event channel closes.
type Dispatcher struct {
	encoder output.Encoder
	writers []output.Writer
	logMu   sync.Mutex
}

func NewDispatcher(enc output.Encoder, writers ...output.Writer) (*Dispatcher, error) {
	if len(writers) == 0 {
		return nil, fmt.Errorf("dispatcher needs at least one writer")
	}
	return &Dispatcher{encoder: enc, writers: writers}, nil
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
	line, err := d.encoder.Encode(ev)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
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
