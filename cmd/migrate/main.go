package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"hookrelay/internal/config"
)

const (
	migrationDirectory = "migrations"
	connectionTimeout  = 5 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(context.Background(), os.Args[1:]); err != nil {
		logger.Error("run migrations", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) (err error) {
	if len(args) != 1 {
		return errors.New("usage: migrate <up|down|status>")
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return errors.New("open PostgreSQL connection")
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close PostgreSQL connection: %w", closeErr)
		}
	}()

	connectCtx, cancel := context.WithTimeout(ctx, connectionTimeout)
	defer cancel()
	if err := db.PingContext(connectCtx); err != nil {
		return errors.New("connect to PostgreSQL")
	}

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set PostgreSQL migration dialect: %w", err)
	}

	switch args[0] {
	case "up":
		return goose.UpContext(ctx, db, migrationDirectory)
	case "down":
		return goose.DownContext(ctx, db, migrationDirectory)
	case "status":
		return goose.StatusContext(ctx, db, migrationDirectory)
	default:
		return errors.New("usage: migrate <up|down|status>")
	}
}
