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
	"github.com/sriinathh/streamview/internal/broker"
	"github.com/sriinathh/streamview/internal/cache"
	"github.com/sriinathh/streamview/internal/config"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/grpc"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/logger"
	"github.com/sriinathh/streamview/internal/metrics"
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

	// 5. Initialize Services and Redpanda Broker
	var brokerProducer *broker.Producer
	var consumerWorker *broker.ConsumerGroupWorker

	if cfg.Broker.Enabled {
		prod, err := broker.NewProducer(cfg.Broker.Brokers, cfg.Broker.Topic, cfg.Broker.WriteTimeout, log)
		if err != nil {
			log.Error("failed to initialize Redpanda broker producer", "error", err)
			os.Exit(1)
		}
		brokerProducer = prod

		worker, err := broker.NewConsumerGroupWorker(
			cfg.Broker.Brokers,
			cfg.Broker.Topic,
			cfg.Broker.GroupID,
			streamEngine,
			viewRepo,
			redisClient,
			log,
		)
		if err != nil {
			log.Error("failed to initialize Redpanda consumer group worker", "error", err)
			os.Exit(1)
		}
		consumerWorker = worker
		consumerWorker.Start(context.Background())
		log.Info("Redpanda durable distributed ingestion and consumer worker active",
			"brokers", cfg.Broker.Brokers,
			"topic", cfg.Broker.Topic,
			"group_id", cfg.Broker.GroupID,
		)
	}

	streamSvc := services.NewStreamService(streamRepo, ingestSvc, streamEngine)
	if brokerProducer != nil {
		streamSvc.SetBrokerProducer(brokerProducer)
	}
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

	// 9. Periodic metrics updater (DB pool stats, active entities, health)
	metricsCtx, metricsCancel := context.WithCancel(context.Background())
	defer metricsCancel()
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-metricsCtx.Done():
				return
			case <-ticker.C:
				sampleCtx, sampleCancel := context.WithTimeout(context.Background(), 1*time.Second)
				if pgDB != nil {
					metrics.Get().UpdateDBPoolStats(pgDB.DB.Stats())
					metrics.Get().SetDBConnected(pgDB.Ping(sampleCtx) == nil)
				}
				if redisClient != nil {
					metrics.Get().SetRedisConnected(redisClient.Ping(sampleCtx) == nil)
				}
				if cfg.Broker.Enabled {
					metrics.Get().SetBrokerConnected(true)
				}
				if streamRepo != nil {
					if c, err := streamRepo.Count(sampleCtx); err == nil {
						metrics.Get().ActiveStreams.Set(float64(c))
					}
				}
				if viewRepo != nil {
					if c, err := viewRepo.Count(sampleCtx); err == nil {
						metrics.Get().ActiveViews.Set(float64(c))
					}
				}
				sampleCancel()
			}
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

		// 1. Stop accepting new HTTP and gRPC traffic
		log.Info("stopping HTTP server")
		if err := srv.Shutdown(ctx); err != nil {
			log.Error("could not gracefully stop HTTP server", "error", err)
			_ = srv.Close()
		}

		log.Info("stopping gRPC server")
		grpcServer.GracefulStop()

		// 2. Flush and close broker producer
		if brokerProducer != nil {
			log.Info("closing Redpanda broker producer")
			_ = brokerProducer.Close()
		}

		// 3. Stop consumer worker, allowing in-flight message to finish DB commit
		if consumerWorker != nil {
			log.Info("stopping Redpanda consumer group worker")
			_ = consumerWorker.Stop()
		}

		// 4. Close database and Redis pools last
		if pgDB != nil {
			_ = pgDB.Close()
		}
		if redisClient != nil {
			_ = redisClient.Close()
		}

		log.Info("server shutdown completed successfully")
	}
}
