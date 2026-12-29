package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"hookrelay/internal/config"
	"hookrelay/internal/dependencies"
	"hookrelay/internal/endpoint"
	"hookrelay/internal/event"
	"hookrelay/internal/handlers"
	"hookrelay/internal/secretbox"
	"hookrelay/internal/server"
	"hookrelay/internal/tenant"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("load configuration", "error", err)
		os.Exit(1)
	}
	box, err := secretbox.New(os.Getenv("HOOKRELAY_ENCRYPTION_KEY"))
	if err != nil {
		logger.Error("load encryption configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	clients, err := dependencies.New(ctx, cfg)
	if err != nil {
		logger.Error("initialize dependencies", "error", err)
		os.Exit(1)
	}

	tenantService := tenant.NewService(tenant.NewPostgresRepository(clients.Postgres()))
	endpointService := endpoint.NewService(endpoint.NewPostgresRepository(clients.Postgres()), box)
	eventService := event.NewService(event.NewPostgresRepository(clients.Postgres()))
	srv := server.New(cfg, logger, clients, handlers.NewAPI(tenantService, endpointService, eventService))
	runErr := srv.Run(ctx)
	closeErr := clients.Close()
	if closeErr != nil {
		logger.Error("close dependencies", "error", closeErr)
	}
	if runErr != nil && !errors.Is(runErr, context.Canceled) {
		logger.Error("run server", "error", runErr)
		os.Exit(1)
	}
	if closeErr != nil {
		os.Exit(1)
	}
}
