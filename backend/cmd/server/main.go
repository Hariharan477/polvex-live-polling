package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/handlers"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/router"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	healthService := services.NewHealthService(cfg.AppEnv, cfg.Version)
	healthHandler := handlers.NewHealthHandler(healthService)
	engine := router.NewRouter(cfg, healthHandler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           engine,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	serverErrCh := make(chan error, 1)
	go func() {
		log.Printf("POLVEX API listening on port %s (env=%s)", cfg.Port, cfg.AppEnv)
		if listenErr := srv.ListenAndServe(); listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
			serverErrCh <- listenErr
		}
		close(serverErrCh)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case listenErr := <-serverErrCh:
		if listenErr != nil {
			return listenErr
		}
		return nil
	case <-ctx.Done():
		log.Println("Shutdown signal received; draining active connections...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if shutdownErr := srv.Shutdown(shutdownCtx); shutdownErr != nil {
		return shutdownErr
	}

	log.Println("POLVEX API shut down cleanly")
	return nil
}
