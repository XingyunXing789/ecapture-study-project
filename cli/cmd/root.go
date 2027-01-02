// Package cmd defines the cobra CLI commands.
// Phase 1: root command only. Later phases add subcommands (bash, mock probe, ...).
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
)

const (
	CliName     = "ecapture-study"
	CliVersion  = "0.14.31"
	CliHomepage = "https://github.com/XingyunXing789/ecapture-study-project"
	CliUpstream = "https://github.com/gojue/ecapture"
	CliAuthor   = "XingyunXing789 (study project, inspired by gojue/ecapture by CFC4N)"
)

// configPath is set by --config/-c and read once in PersistentPreRunE.
var configPath string

var rootCmd = &cobra.Command{
	Use:     "ecapture-study [command]",
	Short:   "Independent study implementation of an eBPF event-capture architecture",
	Version: CliVersion,
	Long: `ecapture-study is an independent study implementation developed by
referencing the public architecture of gojue/ecapture (https://github.com/gojue/ecapture):

  Phase 1: CLI skeleton (cobra root command)          done
  Phase 2: probe framework + mock probe (runs on Windows)  done
  Phase 3: first real eBPF probe (needs WSL2/Linux)   done - hello (execve tracepoint)
  Phase 4: bash command capture module                done - uretprobe on readline
  Phase 5: TLS plaintext capture                      done - uprobe on SSL_write

Architecture reference: gojue/ecapture by CFC4N. Code written independently;
no upstream source copied. Unofficial project, no affiliation. Source-available,
non-commercial (PolyForm Noncommercial License 1.0.0).`,
	Example: `ecapture-study --help
ecapture-study --version
ecapture-study list
ecapture-study bash --dry-run
ecapture-study bash --dry-run --output json --output-file events.log
ecapture-study tls --dry-run
ecapture-study redis --dry-run --comm redis`,
	SilenceErrors: true,
	// Applies to every subcommand. Runs after flag parsing, so explicit flags
	// are already set and can win over the file.
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return loadConfigFile(cmd)
	},
}

// loadConfigFile fills probeCfg from YAML, leaving any flag the user typed
// untouched. Precedence: flag > config file > default.
func loadConfigFile(cmd *cobra.Command) error {
	if configPath == "" {
		return nil
	}
	f, err := config.LoadFile(configPath)
	if err != nil {
		return err
	}
	f.Apply(&probeCfg, func(name string) bool {
		fl := cmd.Flags().Lookup(name)
		return fl != nil && fl.Changed
	})
	return nil
}

// Execute runs the root command. Called once from cli.Start().
func Execute() {
	rootCmd.SetVersionTemplate(CliName + ` {{printf "version %s" .Version}}
`)
	err := rootCmd.Execute()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "",
		"load options from a YAML file (explicit flags take precedence)")
}
