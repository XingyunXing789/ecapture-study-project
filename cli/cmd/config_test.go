package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
)

// probeCommands lists every command that runs a probe. The shared config-precedence
// contract (flag > YAML file > default) holds for all of them, including gotls.
func probeCommands() map[string]*cobra.Command {
	return map[string]*cobra.Command{
		"bash":  bashCmd,
		"zsh":   zshCmd,
		"tls":   tlsCmd,
		"mysql": mysqlCmd,
		"redis": redisCmd,
		"gotls": gotlsCmd,
		"hello": helloCmd,
	}
}

// resetProbeConfig isolates the package-level probeCfg, configPath and cobra
// flag state from other tests: all probe commands bind their flags to the same
// CommonConfig, so a test must leave no changed flag or YAML path behind.
func resetProbeConfig(t *testing.T) {
	t.Helper()
	prevCfg := probeCfg
	prevPath := configPath
	type flagState struct {
		flag    *pflag.Flag
		value   string
		changed bool
	}
	var states []flagState
	for _, cmd := range probeCommands() {
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			states = append(states, flagState{flag: f, value: f.Value.String(), changed: f.Changed})
		})
	}
	t.Cleanup(func() {
		probeCfg = prevCfg
		configPath = prevPath
		for _, s := range states {
			_ = s.flag.Value.Set(s.value)
			s.flag.Changed = s.changed
		}
	})

	probeCfg = config.CommonConfig{}
	configPath = ""
	for _, cmd := range probeCommands() {
		if f := cmd.Flags().Lookup("dry-run"); f != nil {
			_ = f.Value.Set("false")
			f.Changed = false
		}
	}
}

// TestDryRunFlagWritesSharedConfig guards the flag-binding seam: every probe
// command's --dry-run flag must write into the single probeCfg.CommonConfig
// that loadConfigFile and runProbe read. gotls used to bind its own global
// gotlsDryRun, so --dry-run worked while YAML `dry-run: true` did not.
func TestDryRunFlagWritesSharedConfig(t *testing.T) {
	resetProbeConfig(t)
	for name, cmd := range probeCommands() {
		f := cmd.Flags().Lookup("dry-run")
		if f == nil {
			// hello is kernel-only and has no mock mode.
			continue
		}
		if err := cmd.Flags().Set("dry-run", "true"); err != nil {
			t.Fatalf("%s --dry-run: %v", name, err)
		}
		if !probeCfg.DryRun {
			t.Errorf("%s --dry-run did not set probeCfg.DryRun (flag bound to a stray variable)", name)
		}
		_ = f.Value.Set("false")
		f.Changed = false
	}
}

// TestDebugFlagWritesSharedConfig guards the other half of the --debug seam:
// the flag must write into the shared probeCfg that runProbe hands to the
// Runner, which is the only place that reads GetDebug(). A flag bound to a
// stray variable would parse fine and still do nothing.
func TestDebugFlagWritesSharedConfig(t *testing.T) {
	resetProbeConfig(t)
	for name, cmd := range probeCommands() {
		f := cmd.Flags().Lookup("debug")
		if f == nil {
			t.Fatalf("%s has no --debug flag", name)
		}
		if err := cmd.Flags().Set("debug", "true"); err != nil {
			t.Fatalf("%s --debug: %v", name, err)
		}
		if !probeCfg.Debug {
			t.Errorf("%s --debug did not set probeCfg.Debug", name)
		}
		_ = f.Value.Set("false")
		f.Changed = false
	}
}

// TestConfigFileDryRunAppliesToEveryProbeCommand exercises the real
// PersistentPreRunE path: a YAML override must reach every probe command when
// the user did not pass --dry-run explicitly (flag > file > default).
func TestConfigFileDryRunAppliesToEveryProbeCommand(t *testing.T) {
	resetProbeConfig(t)
	path := filepath.Join(t.TempDir(), "dryrun.yaml")
	if err := os.WriteFile(path, []byte("dry-run: true\nmax-events: 1\n"), 0o644); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	configPath = path

	for name, cmd := range probeCommands() {
		probeCfg = config.CommonConfig{}
		if err := loadConfigFile(cmd); err != nil {
			t.Fatalf("%s loadConfigFile: %v", name, err)
		}
		if !probeCfg.DryRun {
			t.Errorf("%s ignored `dry-run: true` from the config file", name)
		}
	}
}

// TestGotlsRunUsesConfigFileDryRun catches the end-to-end consequence of the
// binding drift: runGoTLS rejected a config-file dry-run with "use --dry-run"
// even though the YAML file had already enabled it.
func TestGotlsRunUsesConfigFileDryRun(t *testing.T) {
	resetProbeConfig(t)
	path := filepath.Join(t.TempDir(), "gotls.yaml")
	if err := os.WriteFile(path, []byte("dry-run: true\nmax-events: 1\n"), 0o644); err != nil {
		t.Fatalf("write config file: %v", err)
	}
	configPath = path
	if err := loadConfigFile(gotlsCmd); err != nil {
		t.Fatalf("loadConfigFile: %v", err)
	}
	if err := runGoTLS(gotlsCmd, nil); err != nil {
		t.Fatalf("runGoTLS rejected a config-file dry-run: %v", err)
	}
}
