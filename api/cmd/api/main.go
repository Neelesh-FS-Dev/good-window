// Command api serves the Good Window /v1 REST API.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // embedded IANA zones so the image needs no system tzdata

	"goodwind/api/internal/app"
	"goodwind/api/internal/config"
	"goodwind/api/internal/httpapi"
	"goodwind/api/openapi"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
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

	go app.ServeMetrics(ctx, cfg.MetricsAddr, core.Metrics, core.Log)

	router := httpapi.NewRouter(httpapi.Deps{
		Service:     core.Service,
		Tokens:      core.Tokens,
		Limiter:     core.Limiter,
		Metrics:     core.Metrics,
		Log:         core.Log,
		CORSOrigins: cfg.CORSOrigins,
		TrustProxy:  cfg.TrustProxyHeader,
		Spec:        openapi.Spec,
		Readiness:   core.Readiness(),
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	errCh := make(chan error, 1)
	go func() {
		core.Log.Info("api listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	core.Log.Info("shutting down api")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
