package cmd

import (
	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the hello probe in the factory via init().
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/hello"
)

// helloCmd is the Phase 3 milestone: first real eBPF probe.
// Attaches to the sys_enter_execve tracepoint and prints one event per exec.
// Linux only (root required); on other platforms Start returns an error.
var helloCmd = &cobra.Command{
	Use:   "hello",
	Short: "Capture execve via an eBPF tracepoint (Phase 3, Linux + root)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runProbe(cmd, factory.ProbeTypeHello)
	},
}

func init() {
	rootCmd.AddCommand(helloCmd)
	addOutputFlags(helloCmd)
}
