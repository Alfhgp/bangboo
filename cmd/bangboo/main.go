package main

import (
	"context"
	"errors"
	"fmt"
	_ "image/gif"
	_ "image/png"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	_ "github.com/mattn/go-sqlite3"

	"github.com/alfhgp/bangboo/internal/bangboo"
	"github.com/alfhgp/bangboo/internal/config"
	"github.com/alfhgp/bangboo/internal/database"
	"github.com/alfhgp/bangboo/internal/plugin"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	if err := run(logger); err != nil {
		logger.Error("fatal error", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	context.AfterFunc(ctx, stop)

	db, err := database.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("close database", "err", err)
		}
	}()

	if err := database.Migrate(ctx, db); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	b, err := bangboo.New(cfg, db, logger)
	if err != nil {
		return err
	}

	if err := b.Use(plugin.All()...); err != nil {
		return err
	}

	return b.Run(ctx)
}
