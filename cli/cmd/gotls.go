package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the gotls probe in the factory via init().
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/gotls"
)

// gotlsCmd mirrors upstream cli/cmd/gotls.go. Mock mode in Phase 2;
// real uprobes on Go crypto/tls arrive in Phase 5.
var gotlsCmd = &cobra.Command{
	Use:   "gotls",
	Short: "Capture Go TLS plaintext (mock in Phase 2, eBPF later)",
	RunE:  runGoTLS,
}

func init() {
	rootCmd.AddCommand(gotlsCmd)
	// Bind to the shared probeCfg, like every other probe command. A private
	// flag variable broke the flag > config file > default precedence: YAML
	// `dry-run: true` updated probeCfg.DryRun while runGoTLS still read false.
	gotlsCmd.Flags().BoolVar(&probeCfg.DryRun, "dry-run", false,
		"run the mock probe (no eBPF required; the only mode in Phase 2)")
	addOutputFlags(gotlsCmd)
}

func runGoTLS(cmd *cobra.Command, args []string) error {
	if !probeCfg.DryRun {
		return fmt.Errorf("real eBPF capture is not implemented yet (Phase 5); use --dry-run")
	}
	return runProbe(cmd, factory.ProbeTypeGoTLS)
}
