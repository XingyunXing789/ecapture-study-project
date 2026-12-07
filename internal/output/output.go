// Package output provides the event rendering pipeline: encoder -> writer.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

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

// FileWriter appends encoded events to a file.
type FileWriter struct {
	f *os.File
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

func (w *FileWriter) Close() error { return w.f.Close() }

// NewEncoder returns the encoder for the requested format.
func NewEncoder(format string) (Encoder, error) {
	switch format {
	case "json":
		return JSONEncoder{}, nil
	case "text", "":
		return TextEncoder{}, nil
	default:
		return nil, fmt.Errorf("no encoder for format %q", format)
	}
}
