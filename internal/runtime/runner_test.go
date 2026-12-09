package runtime

import (
	"context"
	"io"
	"testing"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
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
