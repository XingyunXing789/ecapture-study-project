package runtime

import (
	"context"
	"testing"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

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
