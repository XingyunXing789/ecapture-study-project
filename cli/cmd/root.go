// Package cmd defines the cobra CLI commands.
// Phase 1: root command only. Later phases add subcommands (bash, mock probe, ...).
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

const (
	CliName     = "ecapture-study"
	CliVersion  = "0.10.0"
	CliHomepage = "https://github.com/XingyunXing789/ecapture-study-project"
	CliUpstream = "https://github.com/gojue/ecapture"
	CliAuthor   = "XingyunXing789 (study project, inspired by gojue/ecapture by CFC4N)"
)

var rootCmd = &cobra.Command{
	Use:     "ecapture-study [command]",
	Short:   "Learning re-implementation of eCapture's architecture (eBPF TLS capture study)",
	Version: CliVersion,
	Long: `ecapture-study is a study project that rebuilds the architecture of
gojue/ecapture (https://github.com/gojue/ecapture) step by step:

  Phase 1: CLI skeleton (cobra root command)          done
  Phase 2: probe framework + mock probe (runs on Windows)  done
  Phase 3: first real eBPF probe (needs WSL2/Linux)   done - hello (execve tracepoint)
  Phase 4: bash command capture module                done - uretprobe on readline
  Phase 5: TLS plaintext capture                      done - uprobe on SSL_write

Upstream project by CFC4N, Apache License 2.0.`,
	Example: `ecapture-study --help
ecapture-study --version
ecapture-study list
ecapture-study bash --dry-run
ecapture-study bash --dry-run --output json --output-file events.log
ecapture-study tls --dry-run
ecapture-study redis --dry-run --comm redis`,
	SilenceErrors: true,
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
}
