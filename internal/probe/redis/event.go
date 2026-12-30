package redis

import (
	"fmt"
	"strconv"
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
// Bulk strings are length-prefixed, so parsing walks the declared byte counts
// instead of splitting on CRLF: a captured value may itself contain CRLF or
// RESP-looking bytes, and an empty bulk string ($0) is a valid argument.
// Truncated frames (common when a captured read is cut short) keep the
// complete elements parsed so far; malformed framing is returned expanded so
// nothing is lost.
func DecodeRESP(s string) string {
	if !strings.HasPrefix(s, "*") {
		return printable(s)
	}
	header := strings.Index(s, "\r\n")
	if header < 0 {
		return printable(s)
	}
	count, err := strconv.Atoi(s[1:header])
	if err != nil || count <= 0 {
		return printable(s)
	}

	rest := s[header+2:]
	// The array count comes from untrusted capture bytes: a truncated or
	// corrupt read can declare a huge count. Bound the initial slice capacity
	// by both the smallest possible bulk argument ("$0\r\n\r\n") and a small
	// constant, so one garbage packet cannot trigger an OOM before parsing
	// discovers the frame is incomplete.
	const maxPrealloc = 64
	parts := make([]string, 0, min(count, len(rest)/6, maxPrealloc))
	for len(parts) < count && len(rest) > 0 {
		if rest[0] != '$' {
			return printable(s)
		}
		nl := strings.Index(rest, "\r\n")
		if nl < 0 {
			break // truncated bulk header
		}
		n, err := strconv.Atoi(rest[1:nl])
		if err != nil || n < 0 {
			return printable(s)
		}
		rest = rest[nl+2:]
		if len(rest) < n {
			parts = append(parts, rest) // truncated value
			break
		}
		parts = append(parts, rest[:n])
		rest = rest[n:]
		switch {
		case strings.HasPrefix(rest, "\r\n"):
			rest = rest[2:]
		case rest == "" || rest == "\r":
			// Frame ends mid-separator after a complete value.
			rest = ""
		default:
			return printable(s)
		}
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
