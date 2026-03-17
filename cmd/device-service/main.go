package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/winnow/device-agent/internal/config"
	"github.com/winnow/device-agent/internal/downloader"
	"github.com/winnow/device-agent/internal/health"
	"github.com/winnow/device-agent/internal/manifest"
	"github.com/winnow/device-agent/internal/poller"
	"github.com/winnow/device-agent/internal/publisher"
	"github.com/winnow/device-agent/internal/store"
)

func main() {
	// Use structured JSON logging for production deployments.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	slog.Info("Starting Winnow device agent")
	cfg := config.LoadConfig()

	slog.Info("Configuration loaded",
		"endpoint_url", cfg.EndpointURL,
		"output_dir", cfg.OutputDir,
		"state_store_path", cfg.StateStorePath,
		"poll_interval", cfg.PollInterval,
		"health_addr", cfg.HealthAddr,
	)

	// Start health check server (non-blocking).
	health.NewServer(cfg.HealthAddr).Start()

	// Initialize state store.
	stateStore, err := store.NewStore(cfg.StateStorePath)
	if err != nil {
		slog.Error("Failed to initialize state store", "error", err)
		os.Exit(1)
	}

	// Initialize downloader.
	dl, err := downloader.NewHTTPDownloader(cfg.OutputDir)
	if err != nil {
		slog.Error("Failed to initialize downloader", "error", err)
		os.Exit(1)
	}

	// Initialize HTTP manifest client.
	client := manifest.NewHTTPClient(cfg.EndpointURL, cfg.DeviceToken)

	// Initialize dummy MQTT publisher (writes to stdout).
	pub := publisher.NewDummyPublisher()

	// Wire up the poller.
	p := poller.NewPoller(client, stateStore, dl, pub, cfg.PollInterval)

	// Graceful shutdown via OS signal.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		sig := <-sigCh
		slog.Info("Received shutdown signal, draining...", "signal", sig)
		cancel()
	}()

	// Start polling — blocks until context is cancelled and in-flight downloads drain.
	p.Start(ctx)

	slog.Info("Device agent stopped gracefully")
}
