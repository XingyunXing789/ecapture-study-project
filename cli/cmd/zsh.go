package cmd

import (
	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the zsh probe in the factory via init().
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/zsh"
)

// zshCmd captures zsh command lines via a uretprobe on zleentry (ZLE).
// --dry-run: mock events (any platform). Default: real eBPF (Linux + root).
var zshCmd = &cobra.Command{
	Use:   "zsh",
	Short: "Capture zsh command lines (mock with --dry-run, eBPF otherwise)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runProbe(cmd, factory.ProbeTypeZsh)
	},
}

func init() {
	rootCmd.AddCommand(zshCmd)
	zshCmd.Flags().BoolVar(&probeCfg.DryRun, "dry-run", false,
		"run the mock probe (synthetic events, no eBPF required)")
	addOutputFlags(zshCmd)
}
