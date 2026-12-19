package events

import (
	"context"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Limit returns a channel that forwards at most n events from src and then
// closes. If n <= 0 the limit is disabled and src is returned unchanged.
// The forwarding goroutine stops early when src closes or ctx is cancelled.
// Cancellation matters when the consumer abandons the channel: without it,
// the goroutine can stay blocked on an unbuffered send forever (for example
// after a dispatcher error or a signal), leaking one goroutine per run.
func Limit(ctx context.Context, src <-chan domain.Event, n int) <-chan domain.Event {
	if n <= 0 {
		return src
	}
	out := make(chan domain.Event)
	go func() {
		defer close(out)
		for i := 0; i < n; i++ {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-src:
				if !ok {
					return
				}
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}
