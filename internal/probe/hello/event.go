package hello

import (
	"fmt"
	"time"
)

// Event is one execve captured by the kernel tracepoint.
type Event struct {
	at   time.Time
	pid  uint32
	comm string
}

func (e *Event) Type() string { return "hello" }

func (e *Event) Time() time.Time { return e.at }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d", e.pid)
}

func (e *Event) String() string {
	return fmt.Sprintf("EXEC pid=%d comm=%s", e.pid, e.comm)
}

func (e *Event) Fields() map[string]any {
	return map[string]any{
		"pid":  e.pid,
		"comm": e.comm,
	}
}
