package cmd

import (
	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the mysql probe in the factory via init().
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/mysql"
)

// mysqlCmd captures SQL queries read by mysqld. Requires Linux + root;
// use --dry-run for the mock.
var mysqlCmd = &cobra.Command{
	Use:   "mysql",
	Short: "Capture MySQL queries (mock with --dry-run, eBPF otherwise)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runProbe(cmd, factory.ProbeTypeMySQL)
	},
}

func init() {
	rootCmd.AddCommand(mysqlCmd)
	mysqlCmd.Flags().BoolVar(&probeCfg.DryRun, "dry-run", false,
		"run the mock probe (synthetic events, no eBPF required)")
	addOutputFlags(mysqlCmd)
}
