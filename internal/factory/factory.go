// Package factory is the probe registry: probe type name -> constructor.
// Modules register themselves via init(), exactly like upstream
// internal/factory + internal/probe/*/register.go.
package factory

import (
	"fmt"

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

// CreateProbe instantiates a registered probe.
func CreateProbe(probeType ProbeType) (domain.Probe, error) {
	ctor, exists := global.constructors[probeType]
	if !exists {
		return nil, fmt.Errorf("unknown probe type %q (supported: %v)", probeType, SupportedProbes())
	}
	return ctor()
}

// SupportedProbes lists registered probe types.
func SupportedProbes() []ProbeType {
	names := make([]ProbeType, 0, len(global.constructors))
	for t := range global.constructors {
		names = append(names, t)
	}
	return names
}
