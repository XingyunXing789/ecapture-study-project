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

	// Blank import runs the bash probe's init(), registering it in the factory.
	_ "github.com/XingyunXing789/ecapture-study-project/internal/probe/bash"
)

// bashCmd mirrors upstream cli/cmd/bash.go. Phase 2 only supports --dry-run
// (mock capture); real eBPF capture arrives in Phase 3/4.
var bashCmd = &cobra.Command{
	Use:   "bash",
	Short: "Capture bash command lines (mock in Phase 2, eBPF later)",
	RunE:  runBash,
}

var bashConfig = config.CommonConfig{}
var dryRun bool

func init() {
	rootCmd.AddCommand(bashCmd)
	bashCmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"run the mock probe (no eBPF required; the only mode in Phase 2)")
	bashCmd.Flags().StringVar(&bashConfig.OutputFormat, "output", "text",
		"event output format: text | json")
	bashCmd.Flags().StringVar(&bashConfig.OutputFile, "output-file", "",
		"additionally append events to this file")
	bashCmd.Flags().BoolVar(&bashConfig.Debug, "debug", false, "verbose logging")
}

func runBash(cmd *cobra.Command, args []string) error {
	if !dryRun {
		return fmt.Errorf("real eBPF capture is not implemented yet (Phase 3/4); use --dry-run")
	}

	probe, err := factory.CreateProbe(factory.ProbeTypeBash)
	if err != nil {
		return err
	}

	enc, err := output.NewEncoder(bashConfig.OutputFormat)
	if err != nil {
		return err
	}

	// Build the writer set: stdout always, file when requested.
	var writers []output.Writer
	if bashConfig.OutputFile != "" {
		fw, err := output.NewFileWriter(bashConfig.OutputFile)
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

	// Ctrl+C => clean shutdown of probe and dispatcher.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := probe.Initialize(ctx, &bashConfig); err != nil {
		return err
	}
	if err := probe.Start(ctx); err != nil {
		return err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "[*] probe %q started (mock mode)\n[*] press Ctrl+C to stop\n", probe.Name())

	if err := dispatcher.Run(ctx, probe.Events()); err != nil {
		return err
	}

	_ = probe.Stop(context.Background())
	_ = probe.Close()
	fmt.Fprintf(cmd.ErrOrStderr(), "[*] probe %q stopped\n", probe.Name())
	return nil
}
