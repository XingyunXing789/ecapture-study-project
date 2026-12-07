package cmd

import (
	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"

	// Registers the redis probe in the factory via init().
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/redis"
)

// redisCmd captures RESP commands read by redis-server via raw tracepoints.
// Requires Linux + root; use --dry-run for the mock.
var redisCmd = &cobra.Command{
	Use:   "redis",
	Short: "Capture Redis commands (mock with --dry-run, eBPF otherwise)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runProbe(cmd, factory.ProbeTypeRedis)
	},
}

func init() {
	rootCmd.AddCommand(redisCmd)
	redisCmd.Flags().BoolVar(&probeCfg.DryRun, "dry-run", false,
		"run the mock probe (synthetic events, no eBPF required)")
	addOutputFlags(redisCmd)
}
