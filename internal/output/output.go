// Package output provides the event rendering pipeline: encoder -> writer.
package output

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

// appendJSONLine marshals v as a single-line JSON document.
func appendJSONLine(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal event: %w", err)
	}
	return append(b, '\n'), nil
}

// Encoder renders an Event into output bytes.
type Encoder interface {
	Encode(event domain.Event) ([]byte, error)
}

// TextEncoder renders events with their human-readable String() form,
// prefixed by timestamp and source — similar to eCapture's plain output.
type TextEncoder struct{}

func (TextEncoder) Encode(event domain.Event) ([]byte, error) {
	return []byte(fmt.Sprintf("[%s] %s %s\n%s\n",
		event.Time().Format("2006-01-02T15:04:05.000"),
		event.Type(),
		event.Source(),
		event.String(),
	)), nil
}

// JSONEncoder renders one JSON object per event.
type JSONEncoder struct{}

func (JSONEncoder) Encode(event domain.Event) ([]byte, error) {
	obj := map[string]any{
		"type":   event.Type(),
		"time":   event.Time().Format("2006-01-02T15:04:05.000Z07:00"),
		"source": event.Source(),
		"data":   event.Fields(),
	}
	return appendJSONLine(obj)
}

// CSVEncoder renders events as RFC 4180 CSV. The header is written on the
// first event using the sorted field names of that event, then reused so
// every row stays aligned.
type CSVEncoder struct {
	columns []string
}

func (c *CSVEncoder) Encode(event domain.Event) ([]byte, error) {
	fields := event.Fields()
	if c.columns == nil {
		names := make([]string, 0, len(fields)+3)
		names = append(names, "time", "type", "source")
		for k := range fields {
			names = append(names, k)
		}
		// Keep deterministic ordering: fixed prefix, then sorted field names.
		sort.Strings(names[3:])
		c.columns = names

		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		if err := w.Write(c.columns); err != nil {
			return nil, fmt.Errorf("write csv header: %w", err)
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return nil, err
		}
		// Fall through to append the first data row.
		row := c.row(event)
		if err := w.Write(row); err != nil {
			return nil, fmt.Errorf("write csv row: %w", err)
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(c.row(event)); err != nil {
		return nil, fmt.Errorf("write csv row: %w", err)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// row renders one event aligned with c.columns.
func (c *CSVEncoder) row(event domain.Event) []string {
	fields := event.Fields()
	out := make([]string, len(c.columns))
	for i, name := range c.columns {
		switch name {
		case "time":
			out[i] = event.Time().Format(time.RFC3339)
		case "type":
			out[i] = event.Type()
		case "source":
			out[i] = event.Source()
		default:
			if v, ok := fields[name]; ok {
				out[i] = fmt.Sprintf("%v", v)
			}
		}
	}
	return out
}

// Writer receives encoded bytes.
type Writer interface {
	Write(p []byte) error
	Close() error
}

// StdoutWriter writes to standard output.
type StdoutWriter struct{ w io.Writer }

func NewStdoutWriter() *StdoutWriter { return &StdoutWriter{w: os.Stdout} }

func (s *StdoutWriter) Write(p []byte) error {
	_, err := s.w.Write(p)
	return err
}

func (s *StdoutWriter) Close() error { return nil }

// FileWriter appends encoded events to a file. Close is idempotent: both the
// dispatcher and the runner may close it (the runner defers cleanup on error
// exits), and a second close must not report a spurious error.
type FileWriter struct {
	f      *os.File
	closed bool
}

func NewFileWriter(path string) (*FileWriter, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open output file: %w", err)
	}
	return &FileWriter{f: f}, nil
}

func (w *FileWriter) Write(p []byte) error {
	_, err := w.f.Write(p)
	return err
}

func (w *FileWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	return w.f.Close()
}

// NewEncoder returns the encoder for the requested format.
func NewEncoder(format string) (Encoder, error) {
	switch format {
	case "json":
		return JSONEncoder{}, nil
	case "csv":
		return &CSVEncoder{}, nil
	case "pcapng":
		return &PcapngEncoder{}, nil
	case "text", "":
		return TextEncoder{}, nil
	default:
		return nil, fmt.Errorf("no encoder for format %q (supported: text, json, csv, pcapng)", format)
	}
}
