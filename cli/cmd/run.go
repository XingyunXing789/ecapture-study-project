package cmd

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
	"github.com/XingyunXing789/ecapture-study-project/internal/runtime"
)

// shared flags for probe commands
var probeCfg = config.CommonConfig{}

// runProbe hands off to the runtime package. The CLI's only job is parsing
// flags and owning the process signal; orchestration lives in internal/runtime.
func runProbe(cmd *cobra.Command, probeType factory.ProbeType) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	r := &runtime.Runner{
		Cfg:  &probeCfg,
		Type: probeType,
		Log:  cmd.ErrOrStderr(),
		// Structured JSON Lines run records share stderr with the human
		// lines; the event stream (stdout / --output-file) stays untouched.
		RunLog: cmd.ErrOrStderr(),
	}
	return r.Run(ctx)
}

func addOutputFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&probeCfg.OutputFormat, "output", "text", "event output format: text | json | csv | pcapng")
	cmd.Flags().StringVar(&probeCfg.OutputFile, "output-file", "", "additionally append events to this file")
	cmd.Flags().StringVar(&probeCfg.Filter, "filter", "", "keep only events whose text matches this regex")
	cmd.Flags().IntVar(&probeCfg.MaxEvents, "max-events", 0, "stop automatically after this many events (0 = unlimited)")
	cmd.Flags().Uint64Var(&probeCfg.Pid, "pid", 0, "only capture events from this process id (0 = all)")
	cmd.Flags().StringVar(&probeCfg.Comm, "comm", "", "only capture events from processes whose name has this prefix")
	cmd.Flags().BoolVar(&probeCfg.Debug, "debug", false, "verbose logging")
}
