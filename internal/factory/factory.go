// Package factory is the probe registry: probe type name -> constructor.
// Modules register themselves via init(), exactly like upstream
// internal/factory + internal/probe/*/register.go.
package factory

import (
	"fmt"
	"sort"

	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
)

type ProbeType string

const (
	ProbeTypeBash  ProbeType = "bash"
	ProbeTypeHello ProbeType = "hello"
	ProbeTypeGoTLS ProbeType = "gotls"
	ProbeTypeTLS   ProbeType = "tls"
	ProbeTypeRedis ProbeType = "redis"
	ProbeTypeMySQL ProbeType = "mysql"
	ProbeTypeZsh   ProbeType = "zsh"
)

// ProbeConstructor creates a new probe instance.
type ProbeConstructor func() (domain.Probe, error)

type registry struct {
	constructors map[ProbeType]ProbeConstructor
}

var global = &registry{constructors: make(map[ProbeType]ProbeConstructor)}

// RegisterProbe registers a constructor under probeType.
// Called from each module's init(); duplicate registration is an error.
func RegisterProbe(probeType ProbeType, ctor ProbeConstructor) error {
	if ctor == nil {
		return fmt.Errorf("probe %q: constructor must not be nil", probeType)
	}
	if _, exists := global.constructors[probeType]; exists {
		return fmt.Errorf("probe type %q already registered", probeType)
	}
	global.constructors[probeType] = ctor
	return nil
}

// MustRegister registers a constructor and panics if that fails.
//
// Probe packages call it from init(), and init cannot return an error: with
// plain RegisterProbe the error had to be dropped (`_ =`), so a duplicate
// probe type — usually a copy-pasted register.go — silently vanished from
// the registry, `list` hid it, and its command silently ran a different
// probe's constructor. Registration happens once at process start and a
// failure there is a programmer error, so the honest handling is to fail
// before any capture begins, not to capture with the wrong module.
func MustRegister(probeType ProbeType, ctor ProbeConstructor) {
	if err := RegisterProbe(probeType, ctor); err != nil {
		panic(err)
	}
}

// CreateProbe instantiates a registered probe.
func CreateProbe(probeType ProbeType) (domain.Probe, error) {
	ctor, exists := global.constructors[probeType]
	if !exists {
		return nil, fmt.Errorf("unknown probe type %q (supported: %v)", probeType, SupportedProbes())
	}
	return ctor()
}

// SupportedProbes lists registered probe types in a deterministic order.
// Go randomizes map iteration, so an unsorted list would make `ecapture-study
// list` and the "unknown probe type" error message differ from run to run.
func SupportedProbes() []ProbeType { return global.supported() }

// supported returns the registry's probe types sorted lexicographically.
func (r *registry) supported() []ProbeType {
	names := make([]ProbeType, 0, len(r.constructors))
	for t := range r.constructors {
		names = append(names, t)
	}
	sort.Slice(names, func(i, j int) bool { return names[i] < names[j] })
	return names
}
