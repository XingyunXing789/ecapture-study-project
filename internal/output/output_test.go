package output

import (
	"strings"
	"testing"
	"time"
)

type stubEvent struct {
	at time.Time
}

func (e *stubEvent) Type() string    { return "stub" }
func (e *stubEvent) Time() time.Time { return e.at }
func (e *stubEvent) Source() string  { return "pid 1 test" }
func (e *stubEvent) String() string  { return "stub-body" }
func (e *stubEvent) Fields() map[string]any {
	return map[string]any{"k": "v"}
}

func TestTextEncoder(t *testing.T) {
	enc := TextEncoder{}
	out, err := enc.Encode(&stubEvent{at: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "stub") || !strings.Contains(s, "stub-body") {
		t.Fatalf("unexpected text output: %q", s)
	}
}

func TestJSONEncoder(t *testing.T) {
	enc := JSONEncoder{}
	out, err := enc.Encode(&stubEvent{at: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}\n") {
		t.Fatalf("expected single-line JSON object, got %q", s)
	}
	if !strings.Contains(s, `"type":"stub"`) {
		t.Fatalf("missing type field: %q", s)
	}
}

func TestNewEncoderUnknown(t *testing.T) {
	if _, err := NewEncoder("yaml"); err == nil {
		t.Fatal("unknown format should error")
	}
}
