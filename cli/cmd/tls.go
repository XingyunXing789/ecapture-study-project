package cmd

import (
	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the tls probe in the factory via init().
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/tls"
)

// tlsCmd mirrors upstream cli/cmd/tls.go: captures TLS plaintext without a
// MITM proxy or CA certificate. Mock with --dry-run; real OpenSSL SSL_write
// uprobe otherwise (Linux + root).
var tlsCmd = &cobra.Command{
	Use:   "tls",
	Short: "Capture TLS plaintext via OpenSSL SSL_write (mock with --dry-run, eBPF otherwise)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runProbe(cmd, factory.ProbeTypeTLS)
	},
}

func init() {
	rootCmd.AddCommand(tlsCmd)
	tlsCmd.Flags().BoolVar(&probeCfg.DryRun, "dry-run", false,
		"run the mock probe (synthetic events, no eBPF required)")
	addOutputFlags(tlsCmd)
}
