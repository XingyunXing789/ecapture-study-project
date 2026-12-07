package cmd

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/XingyunXing789/ecapture-study-project/internal/config"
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

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := probe.Initialize(ctx, &probeCfg); err != nil {
		return err
	}
	if err := probe.Start(ctx); err != nil {
		return err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "[*] probe %q started\n[*] press Ctrl+C to stop\n", probe.Name())

	if err := dispatcher.Run(ctx, probe.Events()); err != nil {
		return err
	}

	_ = probe.Stop(context.Background())
	_ = probe.Close()
	fmt.Fprintf(cmd.ErrOrStderr(), "[*] probe %q stopped\n", probe.Name())
	return nil
}

func addOutputFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&probeCfg.OutputFormat, "output", "text", "event output format: text | json")
	cmd.Flags().StringVar(&probeCfg.OutputFile, "output-file", "", "additionally append events to this file")
	cmd.Flags().BoolVar(&probeCfg.Debug, "debug", false, "verbose logging")
}
