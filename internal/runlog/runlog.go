// Package runlog emits structured, machine-readable run records as JSON
// Lines, one object per line.
//
// Purpose: the human-readable "[*]" lines on Log tell an operator what
// happened; they are hard to consume programmatically. A runlog Record
// captures who (probe name), when (UTC ts), what (event name) and how
// long (duration_ms) so a supervisor script, test harness or future
// commercial edition can audit captures without parsing prose.
//
// Design rules (kept deliberately small):
//   - one line = one JSON object; a torn line from a crash must not
//     corrupt the whole stream, consumers skip bad lines;
//   - writes never fail the capture: Emit ignores writer errors, audit
//     must not break the pipeline it observes;
//   - every write is mutex-guarded so concurrent goroutines cannot
//     interleave bytes mid-line;
//   - a nil Logger or nil writer is a no-op, so callers never need to
//     nil-check before Emit.
//
// It deliberately does NOT implement extpoints.AuditSink: that package is
// an unwired contract for a future edition, while this package is a real
// implementation. Bridging the two is left to whoever wires that edition.
package runlog

import (
	"encoding/json"
	"io"
	"sync"
	"time"
)

// Record is one JSON-encoded run event.
type Record struct {
	TS         string         `json:"ts"`                    // UTC RFC3339
	Event      string         `json:"event"`                 // run.start | run.stop | run.error
	DurationMS int64          `json:"duration_ms,omitempty"` // how long
	Fields     map[string]any `json:"fields,omitempty"`      // who (probe), counts, errors
}

// Logger writes JSON Lines records to one writer.
type Logger struct {
	w   io.Writer
	now func() time.Time // replaceable for deterministic tests
	mu  sync.Mutex
}

// New returns a Logger writing to w. A nil writer produces a Logger whose
// Emit calls are no-ops.
func New(w io.Writer) *Logger {
	return &Logger{w: w, now: time.Now}
}

// Emit writes one record. event names follow "run.<result>" convention:
// run.start, run.stop, run.error.
func (l *Logger) Emit(event string, fields map[string]any) {
	l.emit(event, 0, fields)
}

// EmitDuration writes one record carrying a duration in milliseconds
// (run.stop and run.error use it).
func (l *Logger) EmitDuration(event string, duration time.Duration, fields map[string]any) {
	l.emit(event, duration.Milliseconds(), fields)
}

func (l *Logger) emit(event string, durationMS int64, fields map[string]any) {
	if l == nil || l.w == nil {
		return
	}
	rec := Record{
		TS:         l.now().UTC().Format(time.RFC3339),
		Event:      event,
		DurationMS: durationMS,
		Fields:     fields,
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return // an unserializable field must not break the capture
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.w.Write(append(line, '\n'))
}
