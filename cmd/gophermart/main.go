// Бинарь gophermart — HTTP-сервер накопительной системы лояльности.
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

	"github.com/Linar2401/go-musthave-diploma-tpl/internal/accrual"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/auth"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/config"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/handlers"
	"github.com/Linar2401/go-musthave-diploma-tpl/internal/storage"
	"go.uber.org/zap"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger, err := zap.NewProduction()
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer func() { _ = logger.Sync() }()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := storage.New(ctx, cfg.DatabaseURI)
	if err != nil {
		return fmt.Errorf("connect storage: %w", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	authMgr := auth.NewManager(cfg.JWTSecret)
	h := handlers.New(st, authMgr, logger)

	accrualClient := accrual.NewClient(cfg.AccrualSystemAddress)
	worker := accrual.NewWorker(st, accrualClient, logger)
	go worker.Run(ctx)

	srv := &http.Server{
		Addr:              cfg.RunAddress,
		Handler:           h.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", zap.String("addr", cfg.RunAddress))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown", zap.Error(err))
	}
	return nil
}
