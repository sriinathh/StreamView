package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sriinathh/streamview/internal/api"
	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/config"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/grpc"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/logger"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/sqlparser"
	"github.com/sriinathh/streamview/internal/storage"
)

const (
	serviceName = "streamview"
	version     = "0.1.0"
)

func main() {
	cfg := config.Load()
	log := logger.Setup(cfg.LogLevel, cfg.Environment)

	log.Info("initializing StreamView backend",
		"service", serviceName,
		"version", version,
		"env", cfg.Environment,
		"port", cfg.Server.Port,
	)

	initCtx, initCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer initCancel()

	// 1. Connect to PostgreSQL
	var streamRepo repository.StreamRepository = repository.NewInMemoryStreamRepository()
	var viewRepo repository.ViewRepository
	var pgDB *storage.PostgresDB

	pgInstance, err := storage.NewPostgresDB(initCtx, cfg.Database, log)
	if err != nil {
		log.Warn("could not connect to PostgreSQL (falling back to thread-safe in-memory storage)", "error", err)
	} else {
		pgDB = pgInstance
		// Run schema migrations automatically on boot
		if err := storage.RunMigrations(initCtx, pgDB.DB, log); err != nil {
			log.Error("database migration failure", "error", err)
			os.Exit(1)
		}
		streamRepo = repository.NewPostgresStreamRepository(pgDB.DB)
		viewRepo = repository.NewPostgresViewRepository(pgDB.DB)
		log.Info("PostgreSQL stream and view repositories initialized")
	}

	// 2. Connect to Redis
	redisClient, err := cache.NewRedisClient(initCtx, cfg.Redis, log)
	if err != nil {
		log.Warn("Redis initialization notice", "error", err)
	}

	// 3. Initialize Engine and Ingestion Service
	streamEngine := engine.NewEngine()
	ingestSvc := ingest.NewIngestionService(streamRepo)

	// 4. State Recovery: Restore persisted views & aggregate states from PostgreSQL into Engine
	if viewRepo != nil {
		persistedViews, err := viewRepo.List(initCtx)
		if err != nil {
			log.Error("failed to load persisted views during startup", "error", err)
		} else {
			restoredCount := 0
			for _, v := range persistedViews {
				states, err := viewRepo.GetAggregateStates(initCtx, v.ID)
				if err != nil {
					log.Warn("could not load aggregate state for view", "view_id", v.ID, "error", err)
				}
				if _, err := streamEngine.RegisterRestoredView(initCtx, v, states); err != nil {
					log.Warn("could not restore view in engine", "view_id", v.ID, "error", err)
				} else {
					restoredCount++
				}
			}
			log.Info("materialized views state restored from PostgreSQL", "restored_views", restoredCount)
		}
	}

	// 5. Initialize Services
	streamSvc := services.NewStreamService(streamRepo, ingestSvc, streamEngine)
	if viewRepo != nil {
		streamSvc.SetViewRepo(viewRepo)
	}
	if redisClient != nil {
		streamSvc.SetCache(redisClient)
	}

	viewSvc := services.NewViewService(streamEngine, streamRepo, ingestSvc)
	if viewRepo != nil {
		viewSvc.SetViewRepo(viewRepo)
	}
	if redisClient != nil {
		viewSvc.SetCache(redisClient)
	}

	// 6. Initialize SQL Compiler & Attach to API Handler
	sqlCompiler := sqlparser.NewCompiler(streamRepo, viewRepo, viewSvc)

	// 7. Initialize HTTP Handlers & Router
	apiHandler := api.NewHandler(serviceName, version, streamSvc, viewSvc)
	apiHandler.SetSQLCompiler(sqlCompiler)

	var dbPing func(context.Context) error
	if pgDB != nil {
		dbPing = pgDB.Ping
	}
	var redisPing func(context.Context) error
	if redisClient != nil {
		redisPing = redisClient.Ping
	}
	apiHandler.SetPingers(dbPing, redisPing)

	router := api.NewRouter(apiHandler, log)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Info("HTTP server listening", "address", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	// 8. Initialize & Start gRPC Server
	grpcServer := grpc.NewServer(serviceName, version, streamSvc, viewSvc, dbPing, redisPing, log)
	grpcAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.GRPCPort)
	go func() {
		if err := grpcServer.Start(grpcAddr); err != nil && !errors.Is(err, net.ErrClosed) {
			log.Error("gRPC server error", "error", err)
		}
	}()

	// Graceful shutdown handling on SIGINT / SIGTERM
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		log.Error("server startup error", "error", err)
		os.Exit(1)
	case sig := <-shutdown:
		log.Info("shutdown signal received", "signal", sig.String())

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(ctx); err != nil {
			log.Error("could not gracefully stop HTTP server", "error", err)
			_ = srv.Close()
		}

		grpcServer.GracefulStop()

		if pgDB != nil {
			_ = pgDB.Close()
		}
		if redisClient != nil {
			_ = redisClient.Close()
		}

		log.Info("server shutdown completed successfully")
	}
}
