package tls

import (
	"fmt"
	"time"
)

// Event is one captured TLS plaintext write (outbound).
type Event struct {
	at      time.Time
	pid     uint32
	comm    string
	payload string
}

func (e *Event) Type() string { return "tls" }

func (e *Event) Time() time.Time { return e.at }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d %s", e.pid, e.comm)
}

func (e *Event) String() string {
	return fmt.Sprintf("pid=%d comm=%s\nPLAINTEXT (SSL_write):\n%s", e.pid, e.comm, printable(e.payload))
}

func (e *Event) Fields() map[string]any {
	return map[string]any{
		"pid":     e.pid,
		"comm":    e.comm,
		"payload": e.payload,
	}
}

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
