// Command api serves the CommunityOS HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/logging"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/tracing"
	"github.com/pradiptac/socman/backend/internal/server"
)

func main() {
	if err := run(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, cfg.LogLevel)
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	flush, err := tracing.Setup(ctx, "api", installation.Release)
	if err != nil {
		return err
	}
	defer func() { _ = flush(context.WithoutCancel(ctx)) }()
	hasher, err := secure.NewHasher(secure.DefaultParams)
	if err != nil {
		return err
	}
	srv, err := server.New(cfg, db, hasher, log)
	if err != nil {
		return err
	}
	handler, err := srv.Handler()
	if err != nil {
		return err
	}
	// Either server failing stops the other.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		cancel(server.Run(ctx, cfg.OpsAddr, server.OpsHandler(srv.Registry(), db.Ping, log), log))
	}()
	err = server.Run(ctx, cfg.HTTPAddr, handler, log)
	return errors.Join(err, ignoreCancel(context.Cause(ctx)))
}

func ignoreCancel(err error) error {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
