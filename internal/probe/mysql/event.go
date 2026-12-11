package mysql

import (
	"fmt"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// MySQL command bytes (subset of the protocol).
const (
	comQuit        = 0x01
	comInitDB      = 0x02
	comQuery       = 0x03
	comPing        = 0x0e
	comStmtPrepare = 0x16
)

// Event is one MySQL packet read by the server.
type Event struct {
	at      time.Time
	pid     uint32
	payload []byte
}

func (e *Event) Type() string { return "mysql" }

func (e *Event) Time() time.Time { return e.at }

func (e *Event) Source() string {
	return fmt.Sprintf("pid %d mysqld", e.pid)
}

func (e *Event) String() string {
	cmd, text := DecodePacket(e.payload)
	if text == "" {
		return fmt.Sprintf("pid=%d %s", e.pid, cmd)
	}
	return fmt.Sprintf("pid=%d %s\n%s", e.pid, cmd, text)
}

func (e *Event) Fields() map[string]any {
	cmd, text := DecodePacket(e.payload)
	return map[string]any{
		"pid":     e.pid,
		"command": cmd,
		"query":   text,
	}
}

// DecodePacket parses one MySQL packet: 3-byte length, sequence id, then a
// command byte and its body. Returns a readable command name and, for
// COM_QUERY, the SQL text.
func DecodePacket(p []byte) (command, text string) {
	if len(p) < 5 {
		return "incomplete", ""
	}
	length := int(p[0]) | int(p[1])<<8 | int(p[2])<<16
	cmd := p[4]

	body := p[5:]
	if max := length - 1; max >= 0 && len(body) > max {
		body = body[:max]
	}

	switch cmd {
	case comQuery:
		return "COM_QUERY", string(body)
	case comInitDB:
		return "COM_INIT_DB", string(body)
	case comPing:
		return "COM_PING", ""
	case comQuit:
		return "COM_QUIT", ""
	case comStmtPrepare:
		return "COM_STMT_PREPARE", string(body)
	default:
		return fmt.Sprintf("COM_0x%02x", cmd), ""
	}
}

// Compile-time contract check against the framework interface.
var _ domain.Event = (*Event)(nil)
