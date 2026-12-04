// Command worker runs the forecast refresh scheduler and alert evaluator.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // embedded IANA zones so the image needs no system tzdata

	"goodwind/api/internal/app"
	"goodwind/api/internal/config"
	"goodwind/api/internal/worker"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	core, err := app.Open(ctx, cfg, app.Stdout)
	if err != nil {
		return err
	}
	defer core.Close()

	go app.ServeMetrics(ctx, cfg.WorkerMetricsAddr, core.Metrics, core.Log)

	w := worker.New(worker.Deps{
		Store:   core.Store,
		Cache:   core.Cache,
		Push:    core.Push,
		Limiter: core.Limiter,
		Redis:   core.Redis,
		Metrics: core.Metrics,
		Log:     core.Log,
		Tick:    cfg.WorkerTick,
	})
	core.Log.Info("worker started", "tick", cfg.WorkerTick.String())
	// Run returns when ctx is cancelled. An in-flight run finishes its current send first.
	return w.Run(ctx)
}
