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
	"github.com/Hariharan477/polvex-live-polling/backend/internal/realtime"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/router"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/database"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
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

	dbClient, err := database.NewClient(cfg.Mongo)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if closeErr := dbClient.Close(closeCtx); closeErr != nil {
			log.Printf("warning: failed to close MongoDB client: %v", closeErr)
		}
	}()

	redisClient, err := redis.NewClient(cfg.Redis)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := redisClient.Close(); closeErr != nil {
			log.Printf("warning: failed to close Redis client: %v", closeErr)
		}
	}()

	verifyInitialConnectivity(cfg.ReadinessTimeout, dbClient, redisClient)

	userRepo := repository.NewMongoUserRepository(dbClient.Database())
	pollRepo := repository.NewMongoPollRepository(dbClient.Database())
	voteRepo := repository.NewMongoVoteRepository(dbClient.Database())
	ensureDatabaseIndexes(cfg.Mongo.ConnectTimeout, userRepo, pollRepo, voteRepo)

	healthService := services.NewHealthServiceWithDependencies(
		cfg.AppEnv,
		cfg.Version,
		cfg.ReadinessTimeout,
		dbClient,
		redisClient,
	)
	healthHandler := handlers.NewHealthHandler(healthService)

	googleVerifier, err := services.NewOfficialGoogleTokenVerifier(context.Background())
	if err != nil {
		return err
	}
	authService := services.NewAuthServiceWithDependencies(
		userRepo,
		cfg.Auth,
		googleVerifier,
		redisClient.SessionRevocations(),
	)
	authHandler := handlers.NewAuthHandler(authService, cfg.Auth)

	voteCounters := redisClient.VoteCounters()
	pollService := services.NewPollServiceWithDependencies(pollRepo, voteRepo, voteCounters)
	pollHandler := handlers.NewPollHandler(pollService)

	pubSubBroker := redisClient.PubSub()
	voteService := services.NewVoteServiceWithPubSub(
		pollRepo,
		voteRepo,
		voteCounters,
		pubSubBroker,
		cfg.Vote.VoterHashSecret,
	)
	voteHandler := handlers.NewVoteHandler(voteService, cfg.Auth, cfg.Vote)

	realtimeHub := realtime.NewHub(pubSubBroker, voteService, realtime.HubConfig{})
	defer realtimeHub.Close()
	wsHandler := handlers.NewWebSocketHandler(realtimeHub, voteService, cfg.CORSAllowedOrigins)

	engine := router.NewRouter(
		cfg,
		healthHandler,
		authHandler,
		authService,
		pollHandler,
		voteHandler,
		wsHandler,
		redisClient.Raw(),
	)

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
		realtimeHub.Close()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if shutdownErr := srv.Shutdown(shutdownCtx); shutdownErr != nil {
		return shutdownErr
	}

	log.Println("POLVEX API shut down cleanly")
	return nil
}

func verifyInitialConnectivity(timeout time.Duration, dbClient *database.Client, redisClient *redis.Client) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := dbClient.Ping(ctx); err != nil {
		log.Printf("warning: initial MongoDB ping failed (/api/v1/ready will report unavailable): %v", err)
	} else {
		log.Println("MongoDB connection verified")
	}

	if err := redisClient.Ping(ctx); err != nil {
		log.Printf("warning: initial Redis ping failed (/api/v1/ready will report unavailable): %v", err)
	} else {
		log.Println("Redis connection verified")
	}
}

func ensureDatabaseIndexes(
	timeout time.Duration,
	userRepo repository.UserRepository,
	pollRepo repository.PollRepository,
	voteRepo repository.VoteRepository,
) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := userRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("warning: failed to ensure user indexes on startup: %v", err)
	}
	if err := pollRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("warning: failed to ensure poll indexes on startup: %v", err)
	}
	if err := voteRepo.EnsureIndexes(ctx); err != nil {
		log.Printf("warning: failed to ensure vote indexes on startup: %v", err)
	}
}
