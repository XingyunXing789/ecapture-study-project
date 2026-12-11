package bash

import (
	"fmt"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Event is one captured bash command line. The struct layout mirrors what a
// real eBPF event would carry (see upstream kern/bash_kern.c event_t).
type Event struct {
	at      time.Time
	pid     uint32
	comm    string
	command string
}

func (e *Event) Type() string { return "bash" }

func (e *Event) Time() time.Time { return e.at }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d %s", e.pid, e.comm)
}

func (e *Event) String() string {
	return fmt.Sprintf("pid=%d comm=%s\nCOMMAND: %s", e.pid, e.comm, e.command)
}

func (e *Event) Fields() map[string]any {
	return map[string]any{
		"pid":     e.pid,
		"comm":    e.comm,
		"command": e.command,
	}
}

// Compile-time contract checks: a probe event must always satisfy the
// framework interface, even if a field rename breaks a method silently.
var _ domain.Event = (*Event)(nil)
