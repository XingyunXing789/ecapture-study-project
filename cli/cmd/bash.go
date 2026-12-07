package cmd

import (
	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Blank import runs the bash probe's init(), registering it in the factory.
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/bash"
)

// bashCmd mirrors upstream cli/cmd/bash.go.
// --dry-run: mock events (any platform). Default: real eBPF uretprobe
// on /bin/bash:readline (Linux + root only).
var bashCmd = &cobra.Command{
	Use:   "bash",
	Short: "Capture bash command lines (mock with --dry-run, eBPF otherwise)",
	RunE:  runBash,
}

func init() {
	rootCmd.AddCommand(bashCmd)
	bashCmd.Flags().BoolVar(&probeCfg.DryRun, "dry-run", false,
		"run the mock probe (synthetic events, no eBPF required)")
	addOutputFlags(bashCmd)
}

func runBash(cmd *cobra.Command, args []string) error {
	return runProbe(cmd, factory.ProbeTypeBash)
}
