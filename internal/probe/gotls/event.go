package gotls

import (
	"fmt"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Event is one captured TLS plaintext record.
type Event struct {
	at      time.Time
	pid     uint32
	comm    string
	dst     string
	payload string
}

func (e *Event) Type() string { return "gotls" }

func (e *Event) Time() time.Time { return e.at }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d %s -> %s", e.pid, e.comm, e.dst)
}

func (e *Event) String() string {
	return fmt.Sprintf("pid=%d comm=%s dst=%s\nPLAINTEXT: %s", e.pid, e.comm, e.dst, e.payload)
}

func (e *Event) Fields() map[string]any {
	return map[string]any{
		"pid":     e.pid,
		"comm":    e.comm,
		"dst":     e.dst,
		"payload": e.payload,
	}
}

// Compile-time contract check against the framework interface.
var _ domain.Event = (*Event)(nil)
