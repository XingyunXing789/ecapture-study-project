package tls

import (
	"fmt"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Direction values must match DIR_OUT / DIR_IN in kern/tls_kern.c.
const (
	DirOutbound = 0 // SSL_write: plaintext leaving the process
	DirInbound  = 1 // SSL_read: plaintext arriving at the process
)

// Event is one captured TLS plaintext chunk.
type Event struct {
	at        time.Time
	pid       uint32
	comm      string
	direction uint32
	payload   string
}

func (e *Event) Type() string { return "tls" }

func (e *Event) Time() time.Time { return e.at }

func (e *Event) Direction() string {
	if e.direction == DirInbound {
		return "in"
	}
	return "out"
}

// Payload returns the captured plaintext bytes (domain.StreamChunk).
func (e *Event) Payload() []byte { return []byte(e.payload) }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d %s (%s)", e.pid, e.comm, e.Direction())
}

func (e *Event) String() string {
	return fmt.Sprintf("pid=%d comm=%s dir=%s\nPLAINTEXT:\n%s",
		e.pid, e.comm, e.Direction(), printable(e.payload))
}

func (e *Event) Fields() map[string]any {
	return map[string]any{
		"pid":       e.pid,
		"comm":      e.comm,
		"direction": e.Direction(),
		"payload":   e.payload,
	}
}

// Compile-time contract checks: the tls event carries a plaintext stream
// chunk, which the pcapng encoder consumes through the typed contract.
var (
	_ domain.Event       = (*Event)(nil)
	_ domain.StreamChunk = (*Event)(nil)
)

// printable keeps control characters visible without mangling the output.
func printable(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '\n' || r == '\t' || r == '\r' || (r >= 0x20 && r < 0x7f) {
			out = append(out, r)
		} else {
			out = append(out, '.')
		}
	}
	return string(out)
}
