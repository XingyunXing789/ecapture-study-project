package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Blank import runs the bash probe's init(), registering it in the factory.
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/bash"
)

// bashCmd mirrors upstream cli/cmd/bash.go. Phase 2 only supports --dry-run
// (mock capture); real eBPF capture arrives in Phase 4.
var bashCmd = &cobra.Command{
	Use:   "bash",
	Short: "Capture bash command lines (mock in Phase 2, eBPF later)",
	RunE:  runBash,
}

var dryRun bool

func init() {
	rootCmd.AddCommand(bashCmd)
	bashCmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"run the mock probe (no eBPF required; the only mode in Phase 2)")
	addOutputFlags(bashCmd)
}

func runBash(cmd *cobra.Command, args []string) error {
	if !dryRun {
		return fmt.Errorf("real eBPF capture is not implemented yet (Phase 3/4); use --dry-run")
	}
	return runProbe(cmd, factory.ProbeTypeBash)
}
