// Command tarot-quest is the single binary entry point. It loads
// configuration, opens the database, runs pending migrations, builds
// the server, and listens for HTTP traffic.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/harveytvt/tarot-quest/internal/config"
	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/server"
)

// Version is the build version. Override at link time:
//
//	go build -ldflags "-X main.Version=v0.1.0" ./cmd/tarot-quest
var Version = "dev"

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "configs/config.yaml", "path to config file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(configPath); err != nil {
		logger.Error("fatal", slog.String("err", err.Error()))
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.LoadFromFile(configPath)
	if err != nil {
		return err
	}
	slog.Info("config loaded", slog.String("addr", cfg.Server.Addr))

	bunDB, err := db.New(cfg.DB.DSN)
	if err != nil {
		return err
	}
	defer bunDB.Close()

	// Verify connectivity early so a bad DSN surfaces with a clear
	// "connect mysql" error rather than as a migration timeout.
	pingCtx, cancelPing := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelPing()
	if err := bunDB.PingContext(pingCtx); err != nil {
		return fmt.Errorf("connect mysql: %w", err)
	}

	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelMigrate()
	if err := db.RunMigrations(migrateCtx, bunDB); err != nil {
		return err
	}
	slog.Info("migrations applied")

	srv, err := server.New(server.Options{Version: Version})
	if err != nil {
		return err
	}

	httpSrv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Register the signal handler BEFORE launching the server so no
	// SIGTERM can be missed in the window between goroutine start and
	// signal.Notify registration.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	idleClosed := make(chan struct{})
	go func() {
		<-ctx.Done()
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown error", slog.String("err", err.Error()))
		}
		close(idleClosed)
	}()

	slog.Info("listening", slog.String("addr", cfg.Server.Addr))
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-idleClosed
	return nil
}
