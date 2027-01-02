package runlog

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestEmitWritesOneJSONLinePerRecord(t *testing.T) {
	fake := time.Date(2027, 1, 2, 15, 4, 5, 0, time.UTC)
	var buf bytes.Buffer
	l := New(&buf)
	l.now = func() time.Time { return fake }

	l.Emit("run.start", map[string]any{"probe": "tls", "output": "json"})
	l.EmitDuration("run.stop", 1500*time.Millisecond,
		map[string]any{"probe": "tls", "events": 42, "filtered": 3})

	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d: %q", len(lines), buf.String())
	}
	var rec Record
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatalf("line 0 is not valid JSON: %v", err)
	}
	if rec.TS != "2027-01-02T15:04:05Z" {
		t.Errorf("ts = %q, want UTC RFC3339", rec.TS)
	}
	if rec.Event != "run.start" || rec.Fields["probe"] != "tls" {
		t.Errorf("record 0 = %+v", rec)
	}
	if rec.DurationMS != 0 {
		t.Errorf("start record should not carry duration, got %d", rec.DurationMS)
	}
	if err := json.Unmarshal([]byte(lines[1]), &rec); err != nil {
		t.Fatalf("line 1 is not valid JSON: %v", err)
	}
	if rec.DurationMS != 1500 || rec.Fields["events"] != float64(42) {
		t.Errorf("stop record = %+v", rec)
	}
}

func TestNilLoggerAndNilWriterAreNoOps(t *testing.T) {
	var nilLogger *Logger
	nilLogger.Emit("run.start", nil) // must not panic

	var buf bytes.Buffer
	l := New(nil) // nil writer
	l.now = func() time.Time { return time.Unix(0, 0) }
	l.Emit("run.stop", nil)
	if buf.Len() != 0 {
		t.Errorf("nil writer must produce no output, got %q", buf.String())
	}
}
