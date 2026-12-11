package zsh

import (
	"fmt"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Event is one captured zsh command line (same shape as the bash event:
// the return value of zleentry is a char* to the finished line).
type Event struct {
	at      time.Time
	pid     uint32
	comm    string
	command string
}

func (e *Event) Type() string { return "zsh" }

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

// Compile-time contract check against the framework interface.
var _ domain.Event = (*Event)(nil)
