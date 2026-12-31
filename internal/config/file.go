package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"
)

// File is the YAML shape of the shared options. Every field is a pointer so
// "not present in the file" stays distinguishable from "explicitly zero"; a
// missing key must never overwrite a flag or a default.
type File struct {
	Output     *string `yaml:"output"`
	OutputFile *string `yaml:"output-file"`
	Filter     *string `yaml:"filter"`
	MaxEvents  *int    `yaml:"max-events"`
	Pid        *uint64 `yaml:"pid"`
	Comm       *string `yaml:"comm"`
	Debug      *bool   `yaml:"debug"`
	DryRun     *bool   `yaml:"dry-run"`
}

// LoadFile reads and validates a YAML config file. Unknown keys are rejected
// so a typo (say "output-file:" vs "outputfile:") fails loudly instead of
// being silently ignored. An empty or comment-only file is a valid "no
// overrides" config, while a second YAML document is rejected: applying only
// the first document would silently drop half of the user's settings.
func LoadFile(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return &f, nil
		}
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		if extra != nil {
			return nil, fmt.Errorf("parse config %s: multiple YAML documents are not supported", path)
		}
	} else if !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	return &f, nil
}

// Apply copies file values into cfg, skipping any key the user set on the
// command line. Precedence is therefore: explicit flag > config file > default.
// changed reports whether a flag with that name was provided.
func (f *File) Apply(cfg *CommonConfig, changed func(name string) bool) {
	pick := func(name string, present bool) bool { return present && !changed(name) }

	if pick("output", f.Output != nil) {
		cfg.OutputFormat = *f.Output
	}
	if pick("output-file", f.OutputFile != nil) {
		cfg.OutputFile = *f.OutputFile
	}
	if pick("filter", f.Filter != nil) {
		cfg.Filter = *f.Filter
	}
	if pick("max-events", f.MaxEvents != nil) {
		cfg.MaxEvents = *f.MaxEvents
	}
	if pick("pid", f.Pid != nil) {
		cfg.Pid = *f.Pid
	}
	if pick("comm", f.Comm != nil) {
		cfg.Comm = *f.Comm
	}
	if pick("debug", f.Debug != nil) {
		cfg.Debug = *f.Debug
	}
	if pick("dry-run", f.DryRun != nil) {
		cfg.DryRun = *f.DryRun
	}
}
