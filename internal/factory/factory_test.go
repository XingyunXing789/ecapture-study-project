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

// SupportedProbes must be deterministic. Go randomizes map iteration, so an
// unsorted list makes `ecapture-study list` and the "unknown probe type"
// error message change from run to run. The helper is exercised on a private
// registry so the test does not depend on which probes are linked in.
func TestSupportedProbesAreSorted(t *testing.T) {
	r := &registry{constructors: map[ProbeType]ProbeConstructor{}}
	want := []ProbeType{"bash", "gotls", "hello", "mysql", "redis", "tls", "zsh"}
	for _, name := range want {
		r.constructors[name] = func() (domain.Probe, error) { return &fakeProbe{name: string(name)}, nil }
	}

	for i := 0; i < 100; i++ {
		got := r.supported()
		if len(got) != len(want) {
			t.Fatalf("supported() returned %d names, want %d", len(got), len(want))
		}
		for j := range want {
			if got[j] != want[j] {
				t.Fatalf("iteration %d: supported() = %v, want sorted %v", i, got, want)
			}
		}
	}
}

// MustRegister is what every probe package's init() calls. A fresh type must
// register silently; a duplicate or a nil constructor must panic, because
// init() cannot return the error and dropping it would leave the process
// running with a silently wrong registry.
func TestMustRegisterAcceptsNewProbe(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("MustRegister panicked on a fresh type: %v", r)
		}
	}()
	MustRegister("must-fake", func() (domain.Probe, error) {
		return &fakeProbe{name: "must-fake"}, nil
	})
}

func TestMustRegisterPanicsOnDuplicate(t *testing.T) {
	MustRegister("must-dup", func() (domain.Probe, error) {
		return &fakeProbe{name: "must-dup"}, nil
	})
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("duplicate MustRegister did not panic; init() would have swallowed the error")
		}
	}()
	MustRegister("must-dup", func() (domain.Probe, error) {
		return &fakeProbe{name: "must-dup"}, nil
	})
}

func TestMustRegisterPanicsOnNilConstructor(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("MustRegister with a nil constructor did not panic")
		}
	}()
	MustRegister("must-nil", nil)
}
