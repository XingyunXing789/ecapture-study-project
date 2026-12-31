package output

import (
	"os"
	"path/filepath"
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

func TestCSVEncoderHeaderOnceAndQuoting(t *testing.T) {
	enc := &CSVEncoder{}
	at := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	first, err := enc.Encode(&stubEvent{at: at})
	if err != nil {
		t.Fatalf("first encode: %v", err)
	}
	// Header + one data row; the stub field value "v" is plain.
	if strings.Count(string(first), "\n") != 2 {
		t.Fatalf("expected header + 1 row, got %q", string(first))
	}
	if !strings.HasPrefix(string(first), "time,type,source,k\n") {
		t.Fatalf("unexpected header: %q", string(first))
	}

	second, err := enc.Encode(&stubEvent{at: at})
	if err != nil {
		t.Fatalf("second encode: %v", err)
	}
	// No repeated header on subsequent events.
	if strings.Contains(string(second), "time,type,source") {
		t.Fatalf("header repeated: %q", string(second))
	}
}

func TestCSVEncoderQuotesCommas(t *testing.T) {
	enc := &CSVEncoder{}
	out, err := enc.Encode(&quotedEvent{})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(out), `"a,b"`) {
		t.Fatalf("comma value should be quoted: %q", string(out))
	}
}

type quotedEvent struct{}

func (e *quotedEvent) Type() string           { return "q" }
func (e *quotedEvent) Time() time.Time        { return time.Unix(0, 0) }
func (e *quotedEvent) Source() string         { return "s" }
func (e *quotedEvent) String() string         { return "s" }
func (e *quotedEvent) Fields() map[string]any { return map[string]any{"note": "a,b"} }

// Both the dispatcher and the runner may close a FileWriter (the runner
// guarantees cleanup on early error exits), so Close must be idempotent.
func TestFileWriterCloseIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.log")
	w, err := NewFileWriter(path)
	if err != nil {
		t.Fatalf("new file writer: %v", err)
	}
	if err := w.Write([]byte("line\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if string(data) != "line\n" {
		t.Fatalf("unexpected file content: %q", string(data))
	}
}

// csvFieldsEvent lets a test drive CSVEncoder with arbitrary field maps.
type csvFieldsEvent struct {
	fields map[string]any
}

func (e *csvFieldsEvent) Type() string           { return "csvtest" }
func (e *csvFieldsEvent) Time() time.Time        { return time.Unix(0, 0).UTC() }
func (e *csvFieldsEvent) Source() string         { return "src" }
func (e *csvFieldsEvent) String() string         { return "body" }
func (e *csvFieldsEvent) Fields() map[string]any { return e.fields }

// The first event freezes the CSV header. A later event carrying a field the
// header does not know about used to be written with that field silently
// dropped: the row was shorter in meaning but looked valid. It must fail
// instead, naming the field and the way out.
func TestCSVEncoderRejectsFieldAddedAfterHeader(t *testing.T) {
	enc := &CSVEncoder{}
	if _, err := enc.Encode(&csvFieldsEvent{fields: map[string]any{"command": "ls"}}); err != nil {
		t.Fatalf("first encode: %v", err)
	}
	_, err := enc.Encode(&csvFieldsEvent{fields: map[string]any{"command": "ls", "extra": "lost"}})
	if err == nil {
		t.Fatal("event with a field outside the frozen header should return an error, not silently drop it")
	}
	if !strings.Contains(err.Error(), "extra") || !strings.Contains(err.Error(), "json") {
		t.Fatalf("error should name the unknown field and point at json output, got: %v", err)
	}
}

// A missing field is not data loss: the cell is simply empty. Lock that in so
// the stricter unknown-field check does not reject sparse events by mistake.
func TestCSVEncoderAllowsMissingField(t *testing.T) {
	enc := &CSVEncoder{}
	if _, err := enc.Encode(&csvFieldsEvent{fields: map[string]any{"a": "1", "b": "2"}}); err != nil {
		t.Fatalf("first encode: %v", err)
	}
	out, err := enc.Encode(&csvFieldsEvent{fields: map[string]any{"a": "3"}})
	if err != nil {
		t.Fatalf("sparse event should encode: %v", err)
	}
	if !strings.HasSuffix(string(out), ",3,\n") {
		t.Fatalf("missing field should leave an empty cell, got %q", string(out))
	}
}

// Fields named after a fixed column used to shadow it: the header listed the
// name twice and row() always wrote the event's built-in value, losing the
// probe's field. Reject the collision at encode time.
func TestCSVEncoderRejectsReservedFieldNames(t *testing.T) {
	for _, reserved := range []string{"time", "type", "source"} {
		t.Run(reserved, func(t *testing.T) {
			enc := &CSVEncoder{}
			_, err := enc.Encode(&csvFieldsEvent{fields: map[string]any{reserved: "probe-value"}})
			if err == nil {
				t.Fatalf("field %q colliding with a reserved column should return an error", reserved)
			}
			if !strings.Contains(err.Error(), reserved) {
				t.Fatalf("error should name the colliding field, got: %v", err)
			}
		})
	}
}

func TestCSVEncoderRejectsEmptyFieldName(t *testing.T) {
	enc := &CSVEncoder{}
	if _, err := enc.Encode(&csvFieldsEvent{fields: map[string]any{"": "x"}}); err == nil {
		t.Fatal("empty field name should return an error")
	}
}
