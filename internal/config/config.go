// Package config holds the CLI-facing configuration structs.
package config

import (
	"fmt"
	"regexp"
)

// CommonConfig carries settings shared by all probes. Mirrors upstream
// internal/config CommonConfig, reduced to what this project needs.
type CommonConfig struct {
	// Debug enables verbose operational logging.
	Debug bool
	// OutputFormat selects the event encoder: "text", "json" or "csv".
	OutputFormat string
	// OutputFile optionally writes events to a file instead of stdout only.
	OutputFile string
	// DryRun selects the mock implementation of a probe (no eBPF needed).
	DryRun bool
	// Filter, when set, keeps only events whose rendered text matches the
	// regular expression. The compiled form lives in FilterRe.
	Filter   string
	FilterRe *regexp.Regexp
	// MaxEvents stops capture after this many events (0 = unlimited).
	MaxEvents int
}

// Validate implements domain.Configuration.
func (c *CommonConfig) Validate() error {
	switch c.OutputFormat {
	case "text", "json", "csv":
	case "":
		c.OutputFormat = "text"
	default:
		return fmt.Errorf("invalid output format %q: must be text, json or csv", c.OutputFormat)
	}

	if c.Filter != "" {
		re, err := regexp.Compile(c.Filter)
		if err != nil {
			return fmt.Errorf("invalid filter regex %q: %w", c.Filter, err)
		}
		c.FilterRe = re
	}
	return nil
}

func (c *CommonConfig) GetDebug() bool        { return c.Debug }
func (c *CommonConfig) GetDryRun() bool       { return c.DryRun }
func (c *CommonConfig) GetFilter() *regexp.Regexp { return c.FilterRe }
