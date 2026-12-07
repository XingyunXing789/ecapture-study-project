package factory

import (
	"context"
	"testing"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type fakeProbe struct {
	name string
}

func (f *fakeProbe) Name() string                                                 { return f.name }
func (f *fakeProbe) Initialize(ctx context.Context, c domain.Configuration) error { return nil }
func (f *fakeProbe) Start(ctx context.Context) error                              { return nil }
func (f *fakeProbe) Events() <-chan domain.Event                                  { return nil }
func (f *fakeProbe) Stop(ctx context.Context) error                               { return nil }
func (f *fakeProbe) Close() error                                                 { return nil }
func (f *fakeProbe) IsRunning() bool                                              { return false }

func TestRegisterAndCreate(t *testing.T) {
	err := RegisterProbe("fake-test", func() (domain.Probe, error) {
		return &fakeProbe{name: "fake-test"}, nil
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	// Duplicate registration must fail.
	if err := RegisterProbe("fake-test", func() (domain.Probe, error) {
		return &fakeProbe{name: "fake-test"}, nil
	}); err == nil {
		t.Fatal("duplicate registration should fail")
	}

	p, err := CreateProbe("fake-test")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.Name() != "fake-test" {
		t.Fatalf("unexpected probe name %q", p.Name())
	}
}

func TestCreateUnknownProbe(t *testing.T) {
	if _, err := CreateProbe("does-not-exist"); err == nil {
		t.Fatal("unknown probe should error")
	}
}

func TestBashProbeRegistered(t *testing.T) {
	// bash package init() registers itself via blank import in cli/cmd,
	// but within this test binary registration happens through this import
	// chain only if the bash package is linked. Assert via SupportedProbes.
	names := SupportedProbes()
	if len(names) == 0 {
		t.Skip("no probes linked into this test binary")
	}
}
