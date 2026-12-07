// Package config holds the CLI-facing configuration structs.
package config

import (
	"fmt"
)

// CommonConfig carries settings shared by all probes. Mirrors upstream
// internal/config CommonConfig, reduced to what Phase 2 needs.
type CommonConfig struct {
	// Debug enables verbose operational logging.
	Debug bool
	// OutputFormat selects the event encoder: "text" or "json".
	OutputFormat string
	// OutputFile optionally writes events to a file instead of stdout only.
	OutputFile string
	// DryRun selects the mock implementation of a probe (no eBPF needed).
	DryRun bool
}

// Validate implements domain.Configuration.
func (c *CommonConfig) Validate() error {
	switch c.OutputFormat {
	case "text", "json":
	case "":
		c.OutputFormat = "text"
	default:
		return fmt.Errorf("invalid output format %q: must be text or json", c.OutputFormat)
	}
	return nil
}

func (c *CommonConfig) GetDebug() bool  { return c.Debug }
func (c *CommonConfig) GetDryRun() bool { return c.DryRun }
