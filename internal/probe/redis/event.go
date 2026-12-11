package redis

import (
	"fmt"
	"strings"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// Event is one RESP payload read from a redis-server client socket.
type Event struct {
	at      time.Time
	pid     uint32
	payload string
}

func (e *Event) Type() string { return "redis" }

func (e *Event) Time() time.Time { return e.at }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d redis-server", e.pid)
}

func (e *Event) String() string {
	return fmt.Sprintf("pid=%d RESP:\n%s", e.pid, printable(e.payload))
}

func (e *Event) Fields() map[string]any {
	return map[string]any{
		"pid":     e.pid,
		"command": DecodeRESP(e.payload),
		"raw":     e.payload,
	}
}

// DecodeRESP turns a RESP array of bulk strings into a readable command line,
// e.g. "*3\r\n$3\r\nset\r\n$1\r\nk\r\n$1\r\nv\r\n" -> "set k v".
// Unknown framing is returned expanded so nothing is lost.
func DecodeRESP(s string) string {
	if !strings.HasPrefix(s, "*") {
		return printable(s)
	}
	lines := strings.Split(s, "\r\n")
	if len(lines) < 2 {
		return printable(s)
	}
	var parts []string
	// lines[0] = "*N", then pairs of "$len", value.
	for i := 2; i < len(lines); i += 2 {
		v := lines[i]
		if v == "" {
			break
		}
		parts = append(parts, v)
	}
	if len(parts) == 0 {
		return printable(s)
	}
	return strings.Join(parts, " ")
}

// printable keeps control characters visible.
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

// Compile-time contract check against the framework interface.
var _ domain.Event = (*Event)(nil)
