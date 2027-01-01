// Package config holds the CLI-facing configuration structs.
package config

import (
	"fmt"
	"math"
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
	// Pid, when non-zero, restricts capture to this process id.
	Pid uint64
	// Comm, when set, restricts capture to processes whose name has this prefix.
	Comm string
}

// Validate implements domain.Configuration.
//
// Validate is deliberately re-entrant: it may run several times on the same
// struct (Runner validates on every Run, and probes validate again in
// Initialize). Derived fields are therefore rebuilt from scratch on every
// call, never merged with state left over from an earlier validation: a
// cleared Filter must also clear the previously compiled FilterRe.
func (c *CommonConfig) Validate() error {
	switch c.OutputFormat {
	case "text", "json", "csv", "pcapng":
	case "":
		c.OutputFormat = "text"
	default:
		return fmt.Errorf("invalid output format %q: must be text, json, csv or pcapng", c.OutputFormat)
	}

	// A negative limit used to reach events.Limit, where n <= 0 disables the
	// limit and the capture silently ran forever. Reject it instead.
	if c.MaxEvents < 0 {
		return fmt.Errorf("invalid --max-events %d: must be 0 (unlimited) or a positive number", c.MaxEvents)
	}

	c.FilterRe = nil
	if c.Filter != "" {
		re, err := regexp.Compile(c.Filter)
		if err != nil {
			return fmt.Errorf("invalid filter regex %q: %w", c.Filter, err)
		}
		c.FilterRe = re
	}

	// Process name must fit the kernel's TASK_COMM_LEN (16 bytes incl. NUL).
	// The check counts bytes, matching len() and the kernel field; the message
	// says "bytes" too, since a multibyte name has fewer characters than bytes
	// and "15 characters" contradicted the rejection it described.
	if len(c.Comm) > 15 {
		return fmt.Errorf("invalid --comm %q: must be at most 15 bytes (kernel TASK_COMM_LEN is 16 including the NUL)", c.Comm)
	}

	// The kernel filter_cfg map stores the pid as a u32, and ebpfutil casts
	// the uint64 --pid down to it. A larger value would wrap: 4294967296
	// becomes 0, which the kernel reads as "any process" (filter silently
	// off), while the mock side compares the full uint64 and matches nothing.
	// Reject the range at the boundary both sides share.
	if c.Pid > math.MaxUint32 {
		return fmt.Errorf("invalid --pid %d: must be at most %d (the kernel filter stores a 32-bit pid)", c.Pid, uint64(math.MaxUint32))
	}
	return nil
}

func (c *CommonConfig) GetDebug() bool            { return c.Debug }
func (c *CommonConfig) GetDryRun() bool           { return c.DryRun }
func (c *CommonConfig) GetFilter() *regexp.Regexp { return c.FilterRe }
func (c *CommonConfig) GetPid() uint64            { return c.Pid }
func (c *CommonConfig) GetComm() string           { return c.Comm }
