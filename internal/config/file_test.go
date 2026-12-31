package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp config: %v", err)
	}
	return path
}

func TestLoadFileParsesAllKeys(t *testing.T) {
	path := writeTemp(t, `
output: json
output-file: events.log
filter: "SELECT"
max-events: 5
pid: 1234
comm: mysqld
debug: true
dry-run: true
`)
	f, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	cfg := &CommonConfig{}
	f.Apply(cfg, func(string) bool { return false })

	if cfg.OutputFormat != "json" || cfg.OutputFile != "events.log" {
		t.Fatalf("output settings = %q/%q", cfg.OutputFormat, cfg.OutputFile)
	}
	if cfg.Filter != "SELECT" || cfg.MaxEvents != 5 {
		t.Fatalf("filter/limit = %q/%d", cfg.Filter, cfg.MaxEvents)
	}
	if cfg.Pid != 1234 || cfg.Comm != "mysqld" {
		t.Fatalf("process filter = %d/%q", cfg.Pid, cfg.Comm)
	}
	if !cfg.Debug || !cfg.DryRun {
		t.Fatalf("bool flags = %v/%v", cfg.Debug, cfg.DryRun)
	}
}

// An explicit flag must win over the file.
func TestApplyFlagPrecedence(t *testing.T) {
	cfg := &CommonConfig{OutputFormat: "text", MaxEvents: 1}
	f := &File{Output: strPtr("json"), MaxEvents: intPtr(99)}

	changed := func(name string) bool { return name == "output" }
	f.Apply(cfg, changed)

	if cfg.OutputFormat != "text" {
		t.Fatalf("output = %q, want the flag value text", cfg.OutputFormat)
	}
	if cfg.MaxEvents != 99 {
		t.Fatalf("max-events = %d, want the file value 99", cfg.MaxEvents)
	}
}

// Keys absent from the file must leave existing values untouched.
func TestApplyLeavesAbsentKeysAlone(t *testing.T) {
	cfg := &CommonConfig{OutputFormat: "csv", Comm: "redis"}
	f := &File{}
	f.Apply(cfg, func(string) bool { return false })

	if cfg.OutputFormat != "csv" || cfg.Comm != "redis" {
		t.Fatalf("absent keys changed the config: %+v", cfg)
	}
}

func TestLoadFileRejectsUnknownKeys(t *testing.T) {
	path := writeTemp(t, "outputformat: json\n")
	if _, err := LoadFile(path); err == nil {
		t.Fatal("expected an error for an unknown key")
	}
}

func TestLoadFileMissingFile(t *testing.T) {
	if _, err := LoadFile(filepath.Join(t.TempDir(), "absent.yaml")); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

// An empty or comment-only config file means "no overrides": it must load
// cleanly and leave the defaults alone instead of failing with EOF.
func TestLoadFileAcceptsEmptyFile(t *testing.T) {
	for name, content := range map[string]string{
		"empty":        "",
		"comment-only": "# nothing to override here\n",
	} {
		f, err := LoadFile(writeTemp(t, content))
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		cfg := &CommonConfig{OutputFormat: "text", MaxEvents: 7}
		f.Apply(cfg, func(string) bool { return false })
		if cfg.OutputFormat != "text" || cfg.MaxEvents != 7 {
			t.Fatalf("%s: empty file changed the config: %+v", name, cfg)
		}
	}
}

// A second YAML document used to be ignored silently, dropping half of the
// settings. It must fail loudly instead.
func TestLoadFileRejectsSecondDocument(t *testing.T) {
	path := writeTemp(t, "output: json\n---\noutput: csv\n")
	if _, err := LoadFile(path); err == nil {
		t.Fatal("expected an error for a multi-document config file")
	}
}

// A trailing document marker (or an empty document after it) carries no
// settings and should not be mistaken for a second document.
func TestLoadFileAcceptsTrailingDocumentMarker(t *testing.T) {
	f, err := LoadFile(writeTemp(t, "output: json\n---\n"))
	if err != nil {
		t.Fatalf("trailing separator should be accepted: %v", err)
	}
	cfg := &CommonConfig{}
	f.Apply(cfg, func(string) bool { return false })
	if cfg.OutputFormat != "json" {
		t.Fatalf("output = %q, want json", cfg.OutputFormat)
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }
