package cmd

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
	"github.com/XingyunXing789/ecapture-study-project/internal/domain"
	"github.com/XingyunXing789/ecapture-study-project/internal/events"
	"github.com/XingyunXing789/ecapture-study-project/internal/factory"
	"github.com/XingyunXing789/ecapture-study-project/internal/output"
)

// shared flags for probe commands
var probeCfg = config.CommonConfig{}

// runProbe wires: factory -> probe -> dispatcher -> writers, with Ctrl+C handling.
// Every subcommand reuses this; only flag setup differs.
func runProbe(cmd *cobra.Command, probeType factory.ProbeType) error {
	probe, err := factory.CreateProbe(probeType)
	if err != nil {
		return err
	}

	enc, err := output.NewEncoder(probeCfg.OutputFormat)
	if err != nil {
		return err
	}

	var writers []output.Writer
	if probeCfg.OutputFile != "" {
		fw, err := output.NewFileWriter(probeCfg.OutputFile)
		if err != nil {
			return err
		}
		writers = append(writers, fw)
	}
	writers = append(writers, output.NewStdoutWriter())

	dispatcher, err := events.NewDispatcher(enc, writers...)
	if err != nil {
		return err
	}
	// Compile-time validated in config.Validate (called by probe.Initialize);
	// re-validate here so the matcher is ready before events flow.
	if err := probeCfg.Validate(); err != nil {
		return err
	}
	if re := probeCfg.GetFilter(); re != nil {
		dispatcher.SetMatcher(func(ev domain.Event) bool {
			return re.MatchString(ev.String())
		})
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := probe.Initialize(ctx, &probeCfg); err != nil {
		return err
	}
	if err := probe.Start(ctx); err != nil {
		return err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "[*] probe %q started\n[*] press Ctrl+C to stop\n", probe.Name())

	if err := dispatcher.Run(ctx, events.Limit(probe.Events(), probeCfg.MaxEvents)); err != nil {
		return err
	}

	_ = probe.Stop(context.Background())
	_ = probe.Close()
	processed, dropped := dispatcher.Stats()
	fmt.Fprintf(cmd.ErrOrStderr(), "[*] probe %q stopped: %d events, %d filtered out\n",
		probe.Name(), processed, dropped)
	for _, sc := range dispatcher.TopSources(3) {
		fmt.Fprintf(cmd.ErrOrStderr(), "    %6d  %s\n", sc.Count, sc.Source)
	}
	return nil
}

func addOutputFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&probeCfg.OutputFormat, "output", "text", "event output format: text | json | csv")
	cmd.Flags().StringVar(&probeCfg.OutputFile, "output-file", "", "additionally append events to this file")
	cmd.Flags().StringVar(&probeCfg.Filter, "filter", "", "keep only events whose text matches this regex")
	cmd.Flags().IntVar(&probeCfg.MaxEvents, "max-events", 0, "stop automatically after this many events (0 = unlimited)")
	cmd.Flags().Uint64Var(&probeCfg.Pid, "pid", 0, "only capture events from this process id (0 = all)")
	cmd.Flags().StringVar(&probeCfg.Comm, "comm", "", "only capture events from processes whose name has this prefix")
	cmd.Flags().BoolVar(&probeCfg.Debug, "debug", false, "verbose logging")
}
