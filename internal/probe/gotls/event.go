package gotls

import (
	"fmt"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Event is one captured TLS plaintext record.
type Event struct {
	at        time.Time
	pid       uint32
	comm      string
	dst       string
	direction string
	payload   string
}

func (e *Event) Type() string { return "gotls" }

func (e *Event) Time() time.Time { return e.at }

// Direction reports the capture direction, defaulting to outbound so the
// typed stream contract stays consistent with internal/probe/tls.
func (e *Event) Direction() string {
	if e.direction == "in" {
		return "in"
	}
	return "out"
}

// Payload returns the captured plaintext bytes (domain.StreamChunk).
func (e *Event) Payload() []byte { return []byte(e.payload) }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d %s -> %s", e.pid, e.comm, e.dst)
}

func (e *Event) String() string {
	return fmt.Sprintf("pid=%d comm=%s dst=%s\nPLAINTEXT: %s", e.pid, e.comm, e.dst, e.payload)
}

func (e *Event) Fields() map[string]any {
	return map[string]any{
		"pid":       e.pid,
		"comm":      e.comm,
		"dst":       e.dst,
		"direction": e.Direction(),
		"payload":   e.payload,
	}
}

// Compile-time contract checks: gotls carries a plaintext stream chunk, so
// pcapng export consumes the raw payload without probe-specific field lookups.
var (
	_ domain.Event       = (*Event)(nil)
	_ domain.StreamChunk = (*Event)(nil)
)
