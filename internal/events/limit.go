package events

import (
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Limit returns a channel that forwards at most n events from src and then
// closes. If n <= 0 the limit is disabled and src is returned unchanged.
// The forwarding goroutine stops early when src closes.
func Limit(src <-chan domain.Event, n int) <-chan domain.Event {
	if n <= 0 {
		return src
	}
	out := make(chan domain.Event)
	go func() {
		defer close(out)
		for i := 0; i < n; i++ {
			ev, ok := <-src
			if !ok {
				return
			}
			out <- ev
		}
	}()
	return out
}
