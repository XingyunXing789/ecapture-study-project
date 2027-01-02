package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the bash probe so the runner can construct it.
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/bash"
)

// The runner must fail before creating a probe when the config is invalid.
func TestRunnerRejectsUnknownFormat(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "nonsense"}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: io.Discard}

	err := r.Run(context.Background())
	if err == nil {
		t.Fatal("expected an error for an unknown output format")
	}
}

// The runner owns orchestration; callers only supply config and a type.
func TestRunnerNeedsNoCobra(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text", MaxEvents: 1, DryRun: true}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: io.Discard}

	// Run to completion with a one-event limit; must not panic or block.
	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
}

// Log is optional for embedders (tests, an HTTP control plane). A nil Log used
// to panic inside fmt.Fprintf once the probe started; the runner must treat it
// as "no progress output" and still complete the run.
func TestRunnerToleratesNilLog(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text", MaxEvents: 1, DryRun: true}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash}

	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run with nil Log: %v", err)
	}
}

// RunLog, when set, must receive one JSON Lines record per run outcome:
// run.start when the probe begins capturing and run.stop with a duration on
// a successful finish. Setup failures (before startedAt is set) emit nothing.
func TestRunnerEmitsRunLogRecords(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text", MaxEvents: 1, DryRun: true}
	var buf bytes.Buffer
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: io.Discard, RunLog: &buf}

	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}

	var events []string
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		var rec struct {
			Event      string `json:"event"`
			DurationMS int64  `json:"duration_ms"`
			Fields     struct {
				Probe string `json:"probe"`
			} `json:"fields"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("runlog line is not valid JSON: %v (%q)", err, line)
		}
		events = append(events, rec.Event)
		if rec.Fields.Probe != string(factory.ProbeTypeBash) {
			t.Errorf("record %q: probe = %q", rec.Event, rec.Fields.Probe)
		}
		if rec.Event == "run.stop" && rec.DurationMS < 0 {
			t.Errorf("run.stop duration must not be negative: %d", rec.DurationMS)
		}
	}
	want := []string{"run.start", "run.stop"}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i, ev := range want {
		if events[i] != ev {
			t.Errorf("events[%d] = %q, want %q", i, events[i], ev)
		}
	}
}

// A nil RunLog must keep the pre-runlog behaviour: no structured records,
// the run still completes.
func TestRunnerToleratesNilRunLog(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text", MaxEvents: 1, DryRun: true}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: io.Discard, RunLog: nil}

	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run with nil RunLog: %v", err)
	}
}

// cleanupProbeType is registered only by this test file so the runner can be
// driven with a probe whose Stop/Close calls are observable.
const cleanupProbeType factory.ProbeType = "runtime-cleanup-test"

var (
	cleanupStopped atomic.Bool
	cleanupClosed  atomic.Bool
)

func init() {
	ctor := func() (domain.Probe, error) {
		return &cleanupProbe{
			ch:      make(chan domain.Event, 1),
			stopped: &cleanupStopped,
			closed:  &cleanupClosed,
		}, nil
	}
	if err := factory.RegisterProbe(cleanupProbeType, ctor); err != nil {
		panic(err)
	}
}

// failingEvent carries a value json.Marshal cannot encode, so the JSON
// encoder fails while the dispatcher consumes it and Run returns an error.
type failingEvent struct{}

func (failingEvent) Type() string           { return "failing" }
func (failingEvent) Time() time.Time        { return time.Unix(0, 0) }
func (failingEvent) Source() string         { return "test" }
func (failingEvent) String() string         { return "failing" }
func (failingEvent) Fields() map[string]any { return map[string]any{"bad": make(chan int)} }

type cleanupProbe struct {
	ch      chan domain.Event
	stopped *atomic.Bool
	closed  *atomic.Bool
}

func (p *cleanupProbe) Name() string { return "cleanup-test" }
func (p *cleanupProbe) Initialize(context.Context, domain.Configuration) error {
	return nil
}
func (p *cleanupProbe) Start(context.Context) error {
	p.ch <- failingEvent{}
	return nil
}
func (p *cleanupProbe) Events() <-chan domain.Event { return p.ch }
func (p *cleanupProbe) Stop(context.Context) error {
	p.stopped.Store(true)
	return nil
}
func (p *cleanupProbe) Close() error {
	p.closed.Store(true)
	return nil
}
func (p *cleanupProbe) IsRunning() bool { return false }

// A probe must be stopped and closed on every exit after Start, including a
// dispatcher error. Otherwise attached eBPF programs and ringbuf readers leak.
func TestRunnerCleansUpProbeOnDispatcherError(t *testing.T) {
	cleanupStopped.Store(false)
	cleanupClosed.Store(false)

	cfg := &config.CommonConfig{OutputFormat: "json"}
	r := &Runner{Cfg: cfg, Type: cleanupProbeType, Log: io.Discard}

	if err := r.Run(context.Background()); err == nil {
		t.Fatal("expected a dispatcher error from an unmarshalable event")
	}
	if !cleanupStopped.Load() {
		t.Error("probe.Stop was not called after the dispatcher failed")
	}
	if !cleanupClosed.Load() {
		t.Error("probe.Close was not called after the dispatcher failed")
	}
}

// contextProbeType is registered only by this file so the test can observe
// the context the runner hands to a probe.
const contextProbeType factory.ProbeType = "runtime-context-test"

var observedCtx = make(chan context.Context, 1)

func init() {
	ctor := func() (domain.Probe, error) {
		return &contextProbe{}, nil
	}
	if err := factory.RegisterProbe(contextProbeType, ctor); err != nil {
		panic(err)
	}
}

type contextProbe struct{}

func (p *contextProbe) Name() string { return "context-test" }
func (p *contextProbe) Initialize(ctx context.Context, _ domain.Configuration) error {
	observedCtx <- ctx
	return nil
}
func (p *contextProbe) Start(context.Context) error { return nil }
func (p *contextProbe) Events() <-chan domain.Event {
	ch := make(chan domain.Event)
	close(ch)
	return ch
}
func (p *contextProbe) Stop(context.Context) error { return nil }
func (p *contextProbe) Close() error               { return nil }
func (p *contextProbe) IsRunning() bool            { return false }

// The runner must cancel the context shared with the event-limit helper when
// it returns, otherwise a consumer that stops early leaves a sender blocked.
func TestRunnerCancelsRunContextOnReturn(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text"}
	r := &Runner{Cfg: cfg, Type: contextProbeType, Log: io.Discard}

	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	select {
	case ctx := <-observedCtx:
		if ctx.Err() == nil {
			t.Fatal("runner did not cancel the context passed to the probe")
		}
	default:
		t.Fatal("probe was never initialized")
	}
}

// startFailProbeType is registered by this test file so the runner can be
// driven with a probe whose Start fails after Initialize succeeded.
const startFailProbeType factory.ProbeType = "runtime-start-fail-test"

var (
	startFailStopped atomic.Bool
	startFailClosed  atomic.Bool
)

func init() {
	ctor := func() (domain.Probe, error) {
		return &startFailProbe{
			stopped: &startFailStopped,
			closed:  &startFailClosed,
		}, nil
	}
	if err := factory.RegisterProbe(startFailProbeType, ctor); err != nil {
		panic(err)
	}
}

type startFailProbe struct {
	stopped *atomic.Bool
	closed  *atomic.Bool
}

func (p *startFailProbe) Name() string { return "start-fail-test" }
func (p *startFailProbe) Initialize(context.Context, domain.Configuration) error {
	return nil
}
func (p *startFailProbe) Start(context.Context) error {
	return fmt.Errorf("start-fail-test: simulated Start failure")
}
func (p *startFailProbe) Events() <-chan domain.Event {
	ch := make(chan domain.Event)
	close(ch)
	return ch
}
func (p *startFailProbe) Stop(context.Context) error {
	p.stopped.Store(true)
	return nil
}
func (p *startFailProbe) Close() error {
	p.closed.Store(true)
	return nil
}
func (p *startFailProbe) IsRunning() bool { return false }

// Initialize may acquire resources before Start is called. If Start fails,
// the runner must still call Close so those resources are released. Stop is
// only meaningful after a successful Start and must not be called here.
func TestRunnerClosesProbeWhenStartFails(t *testing.T) {
	startFailStopped.Store(false)
	startFailClosed.Store(false)

	cfg := &config.CommonConfig{OutputFormat: "text"}
	r := &Runner{Cfg: cfg, Type: startFailProbeType, Log: io.Discard}

	if err := r.Run(context.Background()); err == nil {
		t.Fatal("expected the simulated Start failure")
	}
	if !startFailClosed.Load() {
		t.Error("probe.Close was not called after a failed Start")
	}
	if startFailStopped.Load() {
		t.Error("probe.Stop was called even though Start never succeeded")
	}
}

// Invalid configuration must be rejected before any resource is created:
// a bad --comm or --filter must not leave an empty --output-file on disk.
func TestRunnerValidatesConfigBeforeCreatingResources(t *testing.T) {
	out := filepath.Join(t.TempDir(), "events.log")
	cfg := &config.CommonConfig{
		OutputFormat: "text",
		OutputFile:   out,
		Comm:         "longer-than-task-comm-len",
	}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: io.Discard}

	if err := r.Run(context.Background()); err == nil {
		t.Fatal("expected a validation error for an overly long --comm")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("invalid config created output file %s (stat err = %v)", out, err)
	}
}

// The runner opens --output-file before Start; if Start fails, that file
// handle must still be released. On Windows an open handle also prevents
// removing the temporary file, so os.Remove detects the leak directly.
func TestRunnerClosesOutputFileWhenStartFails(t *testing.T) {
	startFailStopped.Store(false)
	startFailClosed.Store(false)

	out := filepath.Join(t.TempDir(), "events.log")
	cfg := &config.CommonConfig{OutputFormat: "text", OutputFile: out}
	r := &Runner{Cfg: cfg, Type: startFailProbeType, Log: io.Discard}

	if err := r.Run(context.Background()); err == nil {
		t.Fatal("expected the simulated Start failure")
	}
	if err := os.Remove(out); err != nil {
		t.Fatalf("output file handle was not released after Start failed: %v", err)
	}
}

// A nil Cfg used to panic inside Run (nil pointer dereference on
// r.Cfg.Validate). Runner is a library type, so a missing required input must
// be returned as an error, not crash the host process.
func TestRunnerRejectsNilConfig(t *testing.T) {
	var nilRunner *Runner
	if err := nilRunner.Run(context.Background()); err == nil {
		t.Error("Run on a nil *Runner should return an error")
	}
	r := &Runner{Type: factory.ProbeTypeBash, Log: io.Discard}
	if err := r.Run(context.Background()); err == nil {
		t.Error("Run with a nil Cfg should return an error")
	}
}

// initFailProbeType is registered only by this test file so the runner can be
// driven with a probe whose Initialize fails.
const initFailProbeType factory.ProbeType = "runtime-init-fail-test"

var (
	errProbeInit  = errors.New("simulated Initialize failure")
	initFailClose atomic.Bool
)

func init() {
	ctor := func() (domain.Probe, error) { return &initFailProbe{}, nil }
	if err := factory.RegisterProbe(initFailProbeType, ctor); err != nil {
		panic(err)
	}
}

type initFailProbe struct{}

func (p *initFailProbe) Name() string { return "init-fail-test" }
func (p *initFailProbe) Initialize(context.Context, domain.Configuration) error {
	return errProbeInit
}
func (p *initFailProbe) Start(context.Context) error { return nil }
func (p *initFailProbe) Events() <-chan domain.Event {
	ch := make(chan domain.Event)
	close(ch)
	return ch
}
func (p *initFailProbe) Stop(context.Context) error { return nil }
func (p *initFailProbe) Close() error {
	initFailClose.Store(true)
	return nil
}
func (p *initFailProbe) IsRunning() bool { return false }

// Validate is not the only gate before a resource exists. A probe whose
// Initialize fails must not leave an empty --output-file behind, because the
// runner used to open the file before calling Initialize.
func TestRunnerInitFailureCreatesNoOutputFile(t *testing.T) {
	initFailClose.Store(false)
	out := filepath.Join(t.TempDir(), "events.log")
	cfg := &config.CommonConfig{OutputFormat: "text", OutputFile: out}
	r := &Runner{Cfg: cfg, Type: initFailProbeType, Log: io.Discard}

	err := r.Run(context.Background())
	if !errors.Is(err, errProbeInit) {
		t.Fatalf("Run error = %v, want %v", err, errProbeInit)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("Initialize failure left output file %s behind (stat err = %v)", out, statErr)
	}
	if initFailClose.Load() {
		t.Error("probe.Close was called even though Initialize never succeeded")
	}
}

// cleanupErrProbeType is registered only by this test file so the runner can
// be driven with a probe whose Stop and Close both fail.
const cleanupErrProbeType factory.ProbeType = "runtime-cleanup-error-test"

var (
	errProbeStop  = errors.New("simulated Stop failure")
	errProbeClose = errors.New("simulated Close failure")
)

func init() {
	ctor := func() (domain.Probe, error) { return &cleanupErrProbe{}, nil }
	if err := factory.RegisterProbe(cleanupErrProbeType, ctor); err != nil {
		panic(err)
	}
}

type cleanupErrProbe struct{}

func (p *cleanupErrProbe) Name() string { return "cleanup-err-test" }
func (p *cleanupErrProbe) Initialize(context.Context, domain.Configuration) error {
	return nil
}
func (p *cleanupErrProbe) Start(context.Context) error { return nil }
func (p *cleanupErrProbe) Events() <-chan domain.Event {
	ch := make(chan domain.Event)
	close(ch)
	return ch
}
func (p *cleanupErrProbe) Stop(context.Context) error { return errProbeStop }
func (p *cleanupErrProbe) Close() error               { return errProbeClose }
func (p *cleanupErrProbe) IsRunning() bool            { return false }

// Cleanup errors used to be discarded with `_ = probe.Stop(...)`: a normal
// run reported success even when detaching failed. Stop and Close errors must
// be joined into the returned error.
func TestRunnerReturnsCleanupErrors(t *testing.T) {
	cfg := &config.CommonConfig{OutputFormat: "text"}
	r := &Runner{Cfg: cfg, Type: cleanupErrProbeType, Log: io.Discard}

	err := r.Run(context.Background())
	if !errors.Is(err, errProbeStop) {
		t.Errorf("Run error = %v, want it to wrap %v", err, errProbeStop)
	}
	if !errors.Is(err, errProbeClose) {
		t.Errorf("Run error = %v, want it to wrap %v", err, errProbeClose)
	}
}

// --debug is advertised by every probe command ("verbose logging"), stored in
// CommonConfig, exposed through domain.Configuration.GetDebug() and accepted
// in the YAML config file — but until this test nothing ever read it: the
// output with and without --debug was byte-for-byte identical. Debug must now
// emit diagnostics on the runner's Log writer (stderr in the CLI): the
// effective configuration, the encoder/writer pipeline and every event source.
func TestRunnerDebugEmitsConfigPipelineAndSources(t *testing.T) {
	var log bytes.Buffer
	cfg := &config.CommonConfig{
		OutputFormat: "text",
		MaxEvents:    1,
		DryRun:       true,
		Debug:        true,
		Pid:          4242,
		Comm:         "bash",
		Filter:       "whoami",
	}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: &log}

	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	out := log.String()
	for _, want := range []string{
		"[debug] config:",
		"probe=bash",
		"dry-run=true",
		"output=text",
		"pid=4242",
		`comm="bash"`,
		`filter="whoami"`,
		"max-events=1",
		"[debug] pipeline:",
		"encoder=output.TextEncoder",
		"writers=1",
		"[debug] source:",
		"pid 4242 bash",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("debug log missing %q\n--- log ---\n%s", want, out)
		}
	}
}

// Without --debug the runner must stay quiet: no [debug] lines may leak into
// the log. This is the mutation guard for the GetDebug() gate.
func TestRunnerEmitsNoDebugLinesWithoutDebugFlag(t *testing.T) {
	var log bytes.Buffer
	cfg := &config.CommonConfig{OutputFormat: "text", MaxEvents: 1, DryRun: true}
	r := &Runner{Cfg: cfg, Type: factory.ProbeTypeBash, Log: &log}

	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.Contains(log.String(), "[debug]") {
		t.Errorf("no [debug] lines expected when Debug is false, got:\n%s", log.String())
	}
}
