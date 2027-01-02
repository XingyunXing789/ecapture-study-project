// Package domain defines the framework contracts.
// Independent implementation of the contract layer concept from gojue/ecapture public architecture.
package domain

import (
	"context"
	"time"
)

// Event is any piece of data captured by a probe.
// Concrete probes define their own event structs implementing this interface.
type Event interface {
	// Type is a short module tag, e.g. "bash", "tls".
	Type() string
	// Time is when the event was captured.
	Time() time.Time
	// Source identifies the origin, e.g. "pid 1234 /bin/bash".
	Source() string
	// String renders the human-readable (text) form.
	String() string
	// Fields returns key/value data for structured encoders (JSON).
	Fields() map[string]any
}

// StreamChunk is implemented by events that carry captured plaintext in a
// known direction. Encoders that need transport-level framing (pcapng) assert
// this interface instead of looking up probe-specific strings in Fields(),
// so they depend on a contract rather than on one probe's vocabulary.
type StreamChunk interface {
	Event
	Payload() []byte
	Direction() string // "in" or "out"
}

// Probe is the contract every capture module implements.
// The framework only knows this interface — modules self-register in the
// factory via init(), so adding a module requires no framework changes.
type Probe interface {
	// Name returns the unique module identifier, e.g. "bash".
	Name() string
	// Initialize prepares the probe. It must not start capturing yet.
	Initialize(ctx context.Context, cfg Configuration) error
	// Start begins capture (in a real probe: attaches eBPF programs and
	// starts reading perf/ringbuf maps, decoding into Events).
	Start(ctx context.Context) error
	// Events returns the stream this probe pushes decoded events into.
	Events() <-chan Event
	// Stop halts capture without releasing resources. It must be safe to call
	// before Initialize and after a failed Initialize (no-op in those states).
	Stop(ctx context.Context) error
	// Close releases all resources. Called after Stop; also safe before
	// Initialize and after a failed Initialize.
	Close() error
	// IsRunning reports whether the probe is currently capturing.
	IsRunning() bool
}

// Configuration is the validated settings object handed to probes.
type Configuration interface {
	Validate() error
	GetDebug() bool
}
