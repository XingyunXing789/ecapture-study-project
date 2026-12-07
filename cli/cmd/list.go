package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List registered probe modules",
	RunE: func(cmd *cobra.Command, args []string) error {
		probes := factory.SupportedProbes()
		if len(probes) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "no probes registered")
			return nil
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Registered probes:")
		for _, p := range probes {
			fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", p)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}
