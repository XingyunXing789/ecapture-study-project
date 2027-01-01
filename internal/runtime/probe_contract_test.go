package runtime

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
	"github.com/XingyunXing789/ecapture-study-project/internal/output"

	// Link every probe into the registry so this contract test covers all of
	// them, not just the probe imported by runner_test.go.
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/bash"
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/gotls"
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/hello"
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/mysql"
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/redis"
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/tls"
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/zsh"
)

// TestRegisteredProbesHonorUninitializedLifecycle verifies a domain.Probe
// invariant across every registered probe: Start must reject an uninitialized
// probe, while Stop, Close and IsRunning must be safe both before Initialize
// and after a failed Initialize. Runner defers cleanup on early error paths,
// so a nil-context or nil-impl panic there would turn a config error into a
// crash. It is also checked after two successful initializations to ensure a
// re-initialized probe can be cleaned up without leaking its prior context.
func TestRegisteredProbesHonorUninitializedLifecycle(t *testing.T) {
	// Enumerate production probe types explicitly so test-only fakes
	// registered by runner_test.go do not weaken this contract.
	types := []factory.ProbeType{
		factory.ProbeTypeBash,
		factory.ProbeTypeGoTLS,
		factory.ProbeTypeHello,
		factory.ProbeTypeMySQL,
		factory.ProbeTypeRedis,
		factory.ProbeTypeTLS,
		factory.ProbeTypeZsh,
	}
	for _, pt := range types {
		t.Run(string(pt), func(t *testing.T) {
			p, err := factory.CreateProbe(pt)
			if err != nil {
				t.Fatalf("CreateProbe(%q): %v", pt, err)
			}

			if p.IsRunning() {
				t.Error("newly created probe reports IsRunning() == true")
			}
			if err := p.Start(context.Background()); err == nil {
				t.Error("Start before Initialize should return an error")
			}
			if err := p.Stop(context.Background()); err != nil {
				t.Errorf("Stop before Initialize: %v", err)
			}
			if err := p.Close(); err != nil {
				t.Errorf("Close before Initialize: %v", err)
			}

			bad := &config.CommonConfig{OutputFormat: "text", Comm: "longer-than-task-comm-len"}
			if err := p.Initialize(context.Background(), bad); err == nil {
				t.Fatal("Initialize accepted an invalid configuration")
			}
			if err := p.Stop(context.Background()); err != nil {
				t.Errorf("Stop after failed Initialize: %v", err)
			}
			if err := p.Close(); err != nil {
				t.Errorf("Close after failed Initialize: %v", err)
			}

			good := &config.CommonConfig{OutputFormat: "text", DryRun: true}
			for i := 0; i < 2; i++ {
				if err := p.Initialize(context.Background(), good); err != nil {
					t.Fatalf("Initialize #%d: %v", i+1, err)
				}
			}
			if err := p.Stop(context.Background()); err != nil {
				t.Errorf("Stop after re-Initialize: %v", err)
			}
			if err := p.Close(); err != nil {
				t.Errorf("Close after re-Initialize: %v", err)
			}
		})
	}
}

// TestRegisteredProbesCanBeReusedAcrossRuns verifies that a probe instance can
// run more than once. Each generator closes Events() when its run ends, so
// Initialize must hand every run a fresh channel; reusing the closed channel
// would panic on the second run (send on closed channel / close of closed
// channel). It also checks that each run accepts exactly one Start, matching
// the gotls facade (a second Start would spawn a second generator that closes
// the same channel again). hello is excluded because it has no mock generator
// and its real eBPF capture needs Linux and root.
func TestRegisteredProbesCanBeReusedAcrossRuns(t *testing.T) {
	types := []factory.ProbeType{
		factory.ProbeTypeBash,
		factory.ProbeTypeGoTLS,
		factory.ProbeTypeMySQL,
		factory.ProbeTypeRedis,
		factory.ProbeTypeTLS,
		factory.ProbeTypeZsh,
	}
	for _, pt := range types {
		t.Run(string(pt), func(t *testing.T) {
			p, err := factory.CreateProbe(pt)
			if err != nil {
				t.Fatalf("CreateProbe(%q): %v", pt, err)
			}
			cfg := &config.CommonConfig{OutputFormat: "text", DryRun: true}
			for run := 1; run <= 2; run++ {
				if err := p.Initialize(context.Background(), cfg); err != nil {
					t.Fatalf("run #%d Initialize: %v", run, err)
				}
				if err := p.Start(context.Background()); err != nil {
					t.Fatalf("run #%d Start: %v", run, err)
				}
				if err := p.Start(context.Background()); err == nil {
					t.Errorf("run #%d: second Start should fail instead of spawning another generator", run)
				}

				ch := p.Events()
				select {
				case ev, ok := <-ch:
					if !ok {
						t.Fatalf("run #%d: Events() closed before delivering any event", run)
					}
					if ev == nil {
						t.Fatalf("run #%d: received nil event", run)
					}
				case <-time.After(3 * time.Second):
					t.Fatalf("run #%d: timed out waiting for an event", run)
				}

				if err := p.Stop(context.Background()); err != nil {
					t.Fatalf("run #%d Stop: %v", run, err)
				}
				deadline := time.After(3 * time.Second)
				for {
					select {
					case _, ok := <-ch:
						if !ok {
							goto nextRun
						}
					case <-deadline:
						t.Fatalf("run #%d: Events() did not close after Stop", run)
					}
				}
			nextRun:
			}
			if err := p.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
		})
	}
}

// mockProbeTypes lists the registered probes that offer a --dry-run mock.
// hello is excluded: it has no mock generator and needs Linux eBPF/root.
func mockProbeTypes() []factory.ProbeType {
	return []factory.ProbeType{
		factory.ProbeTypeBash,
		factory.ProbeTypeGoTLS,
		factory.ProbeTypeMySQL,
		factory.ProbeTypeRedis,
		factory.ProbeTypeTLS,
		factory.ProbeTypeZsh,
	}
}

// TestRegisteredMockProbesHonorProcessFilter checks the dry-run parity contract
// stated in docs/ARCHITECTURE.md: a mock must apply --pid and --comm exactly
// like the kernel-side skip_event filter, so tests on Windows predict real
// captures on Linux. Every mock sample uses a distinct fake PID (>= 27182) and
// comm, so Pid=1 and a non-matching Comm must suppress all events. An
// unfiltered control run proves the probe is actually emitting.
func TestRegisteredMockProbesHonorProcessFilter(t *testing.T) {
	// The slowest mock ticks every 400ms; 750ms covers almost two ticks.
	const noEventWindow = 750 * time.Millisecond
	filters := []struct {
		name string
		cfg  *config.CommonConfig
	}{
		{"pid mismatch", &config.CommonConfig{OutputFormat: "text", DryRun: true, Pid: 1}},
		{"comm mismatch", &config.CommonConfig{OutputFormat: "text", DryRun: true, Comm: "no-such-process"}},
	}
	for _, pt := range mockProbeTypes() {
		t.Run(string(pt), func(t *testing.T) {
			for _, tc := range filters {
				t.Run(tc.name, func(t *testing.T) {
					p, err := factory.CreateProbe(pt)
					if err != nil {
						t.Fatalf("CreateProbe: %v", err)
					}
					if err := p.Initialize(context.Background(), tc.cfg); err != nil {
						t.Fatalf("Initialize: %v", err)
					}
					if err := p.Start(context.Background()); err != nil {
						t.Fatalf("Start: %v", err)
					}
					select {
					case ev, ok := <-p.Events():
						if ok {
							t.Errorf("%s: emitted %T despite %s", pt, ev, tc.name)
						}
					case <-time.After(noEventWindow):
					}
					if err := p.Stop(context.Background()); err != nil {
						t.Fatalf("Stop: %v", err)
					}
					if err := p.Close(); err != nil {
						t.Fatalf("Close: %v", err)
					}
				})
			}

			// Control: without a process filter the probe must emit a sample.
			p, err := factory.CreateProbe(pt)
			if err != nil {
				t.Fatalf("CreateProbe: %v", err)
			}
			cfg := &config.CommonConfig{OutputFormat: "text", DryRun: true}
			if err := p.Initialize(context.Background(), cfg); err != nil {
				t.Fatalf("Initialize: %v", err)
			}
			if err := p.Start(context.Background()); err != nil {
				t.Fatalf("Start: %v", err)
			}
			defer func() { _ = p.Close() }()
			select {
			case ev, ok := <-p.Events():
				if !ok || ev == nil {
					t.Fatalf("%s: unfiltered control produced no event", pt)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("%s: unfiltered control timed out", pt)
			}
		})
	}
}

// TestGoTLSEventsHonorStreamChunkContract checks that every event emitted by
// the GoTLS probe satisfies domain.StreamChunk and that pcapng frames carry
// the raw captured plaintext instead of the human-readable String() form.
// docs/gotls-design.md requires this contract so pcapng export needs no
// probe-specific field lookups in internal/output.
func TestGoTLSEventsHonorStreamChunkContract(t *testing.T) {
	p, err := factory.CreateProbe(factory.ProbeTypeGoTLS)
	if err != nil {
		t.Fatalf("CreateProbe: %v", err)
	}
	cfg := &config.CommonConfig{OutputFormat: "pcapng", DryRun: true}
	if err := p.Initialize(context.Background(), cfg); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = p.Close() }()

	want := []struct {
		payload   string
		direction string
	}{
		{"GET / HTTP/1.1\r\nHost: example.com\r\n\r\n", "out"},
		{"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok", "in"},
		{"POST /v1/echo HTTP/1.1\r\nHost: api.local\r\n\r\nhello", "out"},
	}

	for i, expected := range want {
		var ev domain.Event
		select {
		case ev = <-p.Events():
		case <-time.After(3 * time.Second):
			t.Fatalf("timed out waiting for event #%d", i+1)
		}

		chunk, ok := ev.(domain.StreamChunk)
		if !ok {
			t.Fatalf("event #%d (%T) does not implement domain.StreamChunk", i+1, ev)
		}
		if got := string(chunk.Payload()); got != expected.payload {
			t.Errorf("event #%d Payload() = %q, want %q", i+1, got, expected.payload)
		}
		if got := chunk.Direction(); got != expected.direction {
			t.Errorf("event #%d Direction() = %q, want %q", i+1, got, expected.direction)
		}

		// Verify the pcapng encoder consumes the typed payload, not String().
		enc := &output.PcapngEncoder{}
		frame, err := enc.Encode(ev)
		if err != nil {
			t.Fatalf("Encode event #%d: %v", i+1, err)
		}
		// SHB (28) + IDB (20) precede the first EPB; caplen at EPB+20.
		epb := frame[48:]
		caplen := binary.LittleEndian.Uint32(epb[20:24])
		pkt := epb[28 : 28+caplen]
		ipLen := int(binary.BigEndian.Uint16(pkt[2:4]))
		if ipLen < 40 || ipLen > len(pkt) {
			t.Fatalf("event #%d invalid IPv4 total length %d (packet %d bytes)", i+1, ipLen, len(pkt))
		}
		if got := string(pkt[40:ipLen]); got != expected.payload {
			t.Errorf("event #%d pcapng TCP payload = %q, want %q", i+1, got, expected.payload)
		}
		if expected.direction == "in" && binary.BigEndian.Uint16(pkt[20:22]) != 443 {
			t.Errorf("event #%d inbound TCP source port = %d, want 443", i+1,
				binary.BigEndian.Uint16(pkt[20:22]))
		}
	}
}

// Initialize must reject a nil configuration with an error for every probe,
// on every platform. The Linux hello probe and the shared facade already did;
// the non-Linux hello stub called cfg.Validate() on a nil interface and
// panicked, so a caller bug crashed the host process instead of returning an
// error like every other probe.
func TestRegisteredProbesRejectNilConfig(t *testing.T) {
	types := []factory.ProbeType{
		factory.ProbeTypeBash,
		factory.ProbeTypeGoTLS,
		factory.ProbeTypeHello,
		factory.ProbeTypeMySQL,
		factory.ProbeTypeRedis,
		factory.ProbeTypeTLS,
		factory.ProbeTypeZsh,
	}
	for _, pt := range types {
		t.Run(string(pt), func(t *testing.T) {
			p, err := factory.CreateProbe(pt)
			if err != nil {
				t.Fatalf("CreateProbe(%q): %v", pt, err)
			}
			if err := p.Initialize(context.Background(), nil); err == nil {
				t.Error("Initialize(nil config) should return an error, not panic or succeed")
			}
		})
	}
}

// TestRegisteredProbesCloseStopsRunningGenerator closes a started probe
// without calling Stop first. domain.Probe says Close releases the probe's
// resources; a generator that keeps running after Close writes into a probe
// that is gone (and in a real eBPF Impl would use unloaded maps). Every mock
// waits one tick (300-400ms) before its first sample, so only an
// implementation whose Close actually cancels the run can close Events()
// within the 150ms budget below. gotls's own mock happened to stop in Close;
// the other five only closed their Impl and left the generator alive.
func TestRegisteredProbesCloseStopsRunningGenerator(t *testing.T) {
	types := []factory.ProbeType{
		factory.ProbeTypeBash,
		factory.ProbeTypeGoTLS,
		factory.ProbeTypeMySQL,
		factory.ProbeTypeRedis,
		factory.ProbeTypeTLS,
		factory.ProbeTypeZsh,
	}
	for _, pt := range types {
		t.Run(string(pt), func(t *testing.T) {
			p, err := factory.CreateProbe(pt)
			if err != nil {
				t.Fatalf("CreateProbe(%q): %v", pt, err)
			}
			cfg := &config.CommonConfig{OutputFormat: "text", DryRun: true}
			if err := p.Initialize(context.Background(), cfg); err != nil {
				t.Fatalf("Initialize: %v", err)
			}
			if err := p.Start(context.Background()); err != nil {
				t.Fatalf("Start: %v", err)
			}
			if err := p.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if p.IsRunning() {
				t.Error("probe reports running immediately after Close returned")
			}
			budget := time.After(150 * time.Millisecond)
			for {
				select {
				case _, ok := <-p.Events():
					if !ok {
						return
					}
					t.Error("event delivered after Close: generator outlived the probe")
					return
				case <-budget:
					t.Fatal("Events() was not closed within 150ms of Close: generator still running")
				}
			}
		})
	}
}

// TestRegisteredProbesStopIsSynchronous verifies that when Stop returns, the
// probe has actually stopped: IsRunning is false and no generator goroutine
// is left to emit into Events(). Before 0.14.23 each mock's Stop only called
// cancel() and returned while the loop was still live, so the probe could
// report running after Stop returned.
func TestRegisteredProbesStopIsSynchronous(t *testing.T) {
	types := []factory.ProbeType{
		factory.ProbeTypeBash,
		factory.ProbeTypeGoTLS,
		factory.ProbeTypeMySQL,
		factory.ProbeTypeRedis,
		factory.ProbeTypeTLS,
		factory.ProbeTypeZsh,
	}
	for _, pt := range types {
		t.Run(string(pt), func(t *testing.T) {
			p, err := factory.CreateProbe(pt)
			if err != nil {
				t.Fatalf("CreateProbe(%q): %v", pt, err)
			}
			cfg := &config.CommonConfig{OutputFormat: "text", DryRun: true}
			if err := p.Initialize(context.Background(), cfg); err != nil {
				t.Fatalf("Initialize: %v", err)
			}
			if err := p.Start(context.Background()); err != nil {
				t.Fatalf("Start: %v", err)
			}
			// Wait for one sample so the generator goroutine has definitely
			// been scheduled and is parked on its ticker.
			select {
			case _, ok := <-p.Events():
				if !ok {
					t.Fatal("Events() closed before delivering a sample")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for a sample")
			}
			if err := p.Stop(context.Background()); err != nil {
				t.Fatalf("Stop: %v", err)
			}
			if p.IsRunning() {
				t.Error("probe still reports running after Stop returned")
			}
			select {
			case _, ok := <-p.Events():
				if ok {
					t.Error("Stop returned but the generator is still delivering events")
				}
			default:
				t.Fatal("Stop returned but Events() is still open: generator has not exited")
			}
		})
	}
}

// firstMockEventComm runs one unfiltered dry-run of the probe and returns the
// simulated process name carried by its first event, if the event exposes one.
func firstMockEventComm(t *testing.T, pt factory.ProbeType) (string, bool) {
	t.Helper()
	p, err := factory.CreateProbe(pt)
	if err != nil {
		t.Fatalf("CreateProbe(%q): %v", pt, err)
	}
	cfg := &config.CommonConfig{OutputFormat: "text", DryRun: true}
	if err := p.Initialize(context.Background(), cfg); err != nil {
		t.Fatalf("%s Initialize: %v", pt, err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("%s Start: %v", pt, err)
	}
	defer func() { _ = p.Close() }()

	select {
	case ev, ok := <-p.Events():
		if !ok || ev == nil {
			t.Fatalf("%s: unfiltered dry-run produced no event", pt)
		}
		v, ok := ev.Fields()["comm"]
		if !ok {
			return "", false
		}
		comm, ok := v.(string)
		if !ok {
			t.Fatalf("%s: comm field has type %T, want string", pt, v)
		}
		return comm, true
	case <-time.After(3 * time.Second):
		t.Fatalf("%s: timed out waiting for the first event", pt)
		return "", false
	}
}

// TestMockProbeEventCommsFitKernelLimit guards the dry-run parity promise from
// the other direction: the simulated process identity itself must be a name
// the kernel could actually report. TASK_COMM_LEN is 16 bytes including the
// NUL, so bpf_get_current_comm yields at most 15 bytes. tls and gotls used to
// emit 17-byte comms ("mock-https-client", "gotls-demo-client"): names no real
// process can have and that config.Validate rejects as --comm, so the mock's
// own identity could not be selected exactly the way a real capture's could.
// The second half demands that --comm <that exact comm> really selects the
// mock's events, not merely that validation accepts the string.
func TestMockProbeEventCommsFitKernelLimit(t *testing.T) {
	for _, pt := range mockProbeTypes() {
		t.Run(string(pt), func(t *testing.T) {
			comm, ok := firstMockEventComm(t, pt)
			if !ok {
				t.Skipf("%s mock events carry no comm field", pt)
			}
			if len(comm) > 15 {
				t.Fatalf("%s mock emits comm %q (%d bytes), longer than the 15-byte kernel comm limit",
					pt, comm, len(comm))
			}

			cfg := &config.CommonConfig{OutputFormat: "text", DryRun: true, Comm: comm, MaxEvents: 1}
			if err := cfg.Validate(); err != nil {
				t.Fatalf("%s mock comm %q is rejected as a --comm filter: %v", pt, comm, err)
			}
			p, err := factory.CreateProbe(pt)
			if err != nil {
				t.Fatalf("CreateProbe(%q): %v", pt, err)
			}
			if err := p.Initialize(context.Background(), cfg); err != nil {
				t.Fatalf("%s Initialize with --comm %q: %v", pt, comm, err)
			}
			if err := p.Start(context.Background()); err != nil {
				t.Fatalf("%s Start with --comm %q: %v", pt, comm, err)
			}
			defer func() { _ = p.Close() }()

			select {
			case ev, ok := <-p.Events():
				if !ok || ev == nil {
					t.Fatalf("%s: --comm %q selected none of the mock's own events", pt, comm)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("%s: timed out waiting for an event with --comm %q", pt, comm)
			}
		})
	}
}
