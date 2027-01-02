// Package runtime owns the capture lifecycle: build a probe, wire the event
// pipeline, run until cancelled, then report statistics.
//
// It exists so the CLI layer only parses flags and calls one function; the
// orchestration can be reused by tests or an HTTP control plane without cobra.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/events"
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
	"github.com/XingyunXing789/ecapture-study-project/internal/output"
	"github.com/XingyunXing789/ecapture-study-project/internal/runlog"
)

// Runner executes one probe to completion.
type Runner struct {
	Cfg  *config.CommonConfig
	Type factory.ProbeType
	Log  io.Writer
	// RunLog optionally receives structured JSON Lines run records
	// (run.start / run.stop / run.error with duration). Unlike Log it is
	// machine-readable and safe to parse programmatically; leave it nil to
	// disable structured auditing entirely.
	RunLog io.Writer
}

// Run wires factory -> probe -> dispatcher -> writers and blocks until the
// context is cancelled or the event limit is reached.
//
// Errors returned here are joined, never dropped: the primary failure plus any
// cleanup failure (probe Stop/Close, output file Close) all reach the caller.
func (r *Runner) Run(ctx context.Context) (err error) {
	if r == nil || r.Cfg == nil {
		return fmt.Errorf("runtime: Runner.Cfg must not be nil")
	}
	// Log is optional: Runner is also meant to be embedded (tests, an HTTP
	// control plane), where a caller may leave Log nil. A nil io.Writer would
	// panic in fmt.Fprintf, so fall back to discarding progress output.
	logw := r.Log
	if logw == nil {
		logw = io.Discard
	}
	// --debug used to be a dead knob: the flag, the YAML key and the
	// GetDebug() method on domain.Configuration all existed, but nothing read
	// them, so --debug printed exactly the same output as no flag at all.
	// With the gate below the flag finally has a consumer: "[debug]" lines
	// describing the effective configuration, the output pipeline and every
	// event source go to Log (stderr for the CLI), leaving event streams
	// (stdout / --output-file) untouched.
	debug := r.Cfg.GetDebug()
	debugf := func(format string, args ...any) {
		if !debug {
			return
		}
		fmt.Fprintf(logw, "[debug] "+format+"\n", args...)
	}

	// Structured run records (who / when / what / how long) go to RunLog
	// when set. The emit defer is registered here, before any early return,
	// so every exit path reports either run.stop or run.error with the
	// final joined err. startedAt stays zero until a probe is actually
	// running, so a failure during setup reports setup only.
	audit := runlog.New(r.RunLog)
	var startedAt time.Time
	defer func() {
		if startedAt.IsZero() {
			return
		}
		fields := map[string]any{
			"probe":      r.Type,
			"output":     r.Cfg.OutputFormat,
			"dry-run":    r.Cfg.GetDryRun(),
			"max-events": r.Cfg.MaxEvents,
		}
		event := "run.stop"
		if err != nil {
			event = "run.error"
			fields["error"] = err.Error()
		}
		audit.EmitDuration(event, time.Since(startedAt), fields)
	}()

	// The limit helper forwards events in its own goroutine. Cancel that
	// goroutine on every exit path, including errors and early cancellation,
	// so a failed run cannot leave a sender blocked on an abandoned channel.
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Validate before creating any resource: a bad --comm or --filter must
	// fail fast without constructing a probe or touching --output-file.
	if err := r.Cfg.Validate(); err != nil {
		return err
	}
	// Logged after Validate so it shows the normalized values (for example the
	// default OutputFormat "text") the run is actually going to use.
	debugf("config: probe=%s dry-run=%v output=%s output-file=%q filter=%q max-events=%d pid=%d comm=%q",
		r.Type, r.Cfg.GetDryRun(), r.Cfg.OutputFormat, r.Cfg.OutputFile, r.Cfg.Filter,
		r.Cfg.MaxEvents, r.Cfg.Pid, r.Cfg.Comm)

	probe, err := factory.CreateProbe(r.Type)
	if err != nil {
		return err
	}

	enc, err := output.NewEncoder(r.Cfg.OutputFormat)
	if err != nil {
		return err
	}

	// Initialize before opening --output-file. A probe that fails to prepare
	// (missing eBPF object, no permission, ...) must not leave an empty file
	// behind: no output resource exists until the probe is ready to run.
	if err := probe.Initialize(runCtx, r.Cfg); err != nil {
		return err
	}
	// Initialize may already acquire resources (loaded objects, opened maps).
	// Register Close before Start so every later exit releases them, even
	// when Start fails. Defers run last-in-first-out, so the Stop defer
	// registered below still executes before Close.
	defer func() {
		if cerr := probe.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close probe: %w", cerr))
		}
	}()

	var writers []output.Writer
	if r.Cfg.OutputFile != "" {
		fw, ferr := output.NewFileWriter(r.Cfg.OutputFile)
		if ferr != nil {
			return ferr
		}
		// The dispatcher closes its writers on every exit, but an error
		// before dispatcher.Run (for example a failed Start) would leak this
		// file handle. FileWriter.Close is idempotent, so the second close
		// (from the dispatcher) returns nil and this defer reports any close
		// error from the early-exit path.
		defer func() {
			if cerr := fw.Close(); cerr != nil {
				err = errors.Join(err, fmt.Errorf("close output file: %w", cerr))
			}
		}()
		writers = append(writers, fw)
	}
	writers = append(writers, output.NewStdoutWriter())

	dispatcher, err := events.NewDispatcher(enc, writers...)
	if err != nil {
		return err
	}
	if re := r.Cfg.GetFilter(); re != nil {
		dispatcher.SetMatcher(func(ev domain.Event) bool {
			return re.MatchString(ev.String())
		})
	}
	debugf("pipeline: encoder=%T writers=%d regex-filter=%v", enc, len(writers), r.Cfg.GetFilter() != nil)

	if err := probe.Start(runCtx); err != nil {
		return err
	}
	// A started probe owns resources (attached programs, ringbuf readers).
	// Release them on every exit path, including a dispatcher error, so a
	// failed run cannot leave eBPF programs or readers behind.
	defer func() {
		if serr := probe.Stop(context.Background()); serr != nil {
			err = errors.Join(err, fmt.Errorf("stop probe: %w", serr))
		}
	}()
	fmt.Fprintf(logw, "[*] probe %q started\n[*] press Ctrl+C to stop\n", probe.Name())
	// Audit the start only after the probe is really capturing. A failed
	// Start exits before this line with startedAt still zero, so setup
	// failures are not audited here — the caller already receives that
	// error through the normal return path.
	startedAt = time.Now()
	audit.Emit("run.start", map[string]any{
		"probe":   r.Type,
		"output":  r.Cfg.OutputFormat,
		"dry-run": r.Cfg.GetDryRun(),
	})

	if err := dispatcher.Run(runCtx, events.Limit(runCtx, probe.Events(), r.Cfg.MaxEvents)); err != nil {
		return err
	}

	processed, dropped := dispatcher.Stats()
	fmt.Fprintf(logw, "[*] probe %q stopped: %d events, %d filtered out\n",
		probe.Name(), processed, dropped)
	for _, sc := range dispatcher.TopSources(3) {
		fmt.Fprintf(logw, "    %6d  %s\n", sc.Count, sc.Source)
	}
	// The normal summary truncates sources to the top three. --debug lists
	// every source so a run with many short-lived processes is diagnosable.
	if debug {
		for _, sc := range dispatcher.TopSources(0) {
			fmt.Fprintf(logw, "[debug] source: %6d  %s\n", sc.Count, sc.Source)
		}
	}
	return nil
}
