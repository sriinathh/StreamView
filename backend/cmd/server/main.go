package main

import (
	"context"
	"encoding/json"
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
	"github.com/sriinathh/streamview/internal/saas"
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

	if err := cfg.Validate(); err != nil {
		log.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	log.Info("initializing StreamView backend",
		"service", serviceName,
		"version", version,
		"env", cfg.Environment,
		"mode", cfg.Mode,
		"worker_id", cfg.Worker.ID,
		"port", cfg.Server.Port,
	)

	initCtx, initCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer initCancel()

	// 1. Connect to PostgreSQL
	var streamRepo repository.StreamRepository = repository.NewInMemoryStreamRepository()
	var viewRepo repository.ViewRepository
	var eventRepo repository.EventRepository = repository.NewInMemoryEventRepository()
	var platformRepo repository.PlatformRepository = repository.NewInMemoryPlatformRepository()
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
		eventRepo = repository.NewPostgresEventRepository(pgDB.DB)
		platformRepo = repository.NewPostgresPlatformRepository(pgDB.DB)
		log.Info("PostgreSQL stream and view repositories initialized")
	}
	if cfg.SaaS.Enabled && pgDB == nil {
		log.Error("SaaS mode requires PostgreSQL; in-memory fallback is disabled")
		os.Exit(1)
	}

	// 2. Connect to Redis
	redisClient, err := cache.NewRedisClient(initCtx, cfg.Redis, log)
	if err != nil {
		log.Warn("Redis initialization notice", "error", err)
	}

	// 3. Initialize Engine and Ingestion Service
	streamEngine := engine.NewEngine()
	if pgDB != nil {
		wmMgr := engine.NewWatermarkManager(5*time.Second, pgDB.DB)
		if err := wmMgr.LoadWatermarks(initCtx); err != nil {
			log.Warn("could not load persisted stream watermarks", "error", err)
		} else {
			log.Info("loaded stream watermarks from PostgreSQL", "count", len(wmMgr.GetAllWatermarks()))
		}
		streamEngine.SetWatermarkManager(wmMgr)
	}
	ingestSvc := ingest.NewIngestionService(streamRepo)
	ingestSvc.SetEventRepository(eventRepo)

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

	// 4b. Background Window Cleaner for retention and expiration (combined and worker modes)
	var windowCleaner *engine.WindowCleaner
	if pgDB != nil && (cfg.Mode == "combined" || cfg.Mode == "worker") {
		windowCleaner = engine.NewWindowCleaner(
			engine.CleanerConfig{
				Interval:         1 * time.Minute,
				DefaultRetention: 30 * 24 * time.Hour,
			},
			streamEngine,
			pgDB.DB,
			log,
		)
		windowCleaner.Start(context.Background())
		log.Info("background window state cleaner active", "retention", "30d", "sweep_interval", "1m")
	}

	// 5. Initialize Services and Redpanda Broker
	var brokerProducer *broker.Producer
	var consumerWorker *broker.ConsumerGroupWorker

	if cfg.Broker.Enabled {
		if cfg.Mode == "combined" || cfg.Mode == "api" {
			prod, err := broker.NewProducer(cfg.Broker.Brokers, cfg.Broker.Topic, cfg.Broker.WriteTimeout, log)
			if err != nil {
				log.Error("failed to initialize Redpanda broker producer", "error", err)
				os.Exit(1)
			}
			brokerProducer = prod
		}

		if cfg.Mode == "combined" || cfg.Mode == "worker" {
			worker, err := broker.NewConsumerGroupWorkerWithID(
				cfg.Broker.Brokers,
				cfg.Broker.Topic,
				cfg.Broker.GroupID,
				cfg.Worker.ID,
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
				"worker_id", cfg.Worker.ID,
				"brokers", cfg.Broker.Brokers,
				"topic", cfg.Broker.Topic,
				"group_id", cfg.Broker.GroupID,
			)
		}
	}

	streamSvc := services.NewStreamService(streamRepo, ingestSvc, streamEngine)
	streamSvc.SetEventRepository(eventRepo)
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
	viewSvc.SetHistoryBackfillEnabled(!cfg.Broker.Enabled)
	if viewRepo != nil {
		viewSvc.SetViewRepo(viewRepo)
	}
	if redisClient != nil {
		viewSvc.SetCache(redisClient)
	}

	// 6. Initialize SQL Compiler & Attach to API Handler
	sqlCompiler := sqlparser.NewCompiler(streamRepo, viewRepo, viewSvc)
	platformSvc := services.NewPlatformService(platformRepo, streamSvc)
	var authService *saas.AuthService
	var authHTTP *saas.HTTPHandler
	if cfg.SaaS.Enabled {
		var mailer saas.EmailSender
		if cfg.SaaS.EmailAPIKey != "" && cfg.SaaS.EmailFrom != "" {
			mailer = saas.NewResendSender(cfg.SaaS.EmailAPIKey, cfg.SaaS.EmailFrom)
		} else {
			mailer = saas.NewLogEmailSender(log)
		}
		authService = saas.NewAuthService(pgDB.DB, mailer, saas.AuthConfig{
			Environment: cfg.Environment,
			PublicURL:   cfg.SaaS.PublicAppURL,
		})
		authHTTP = saas.NewHTTPHandler(authService, cfg.Environment, log)

		billingSvc := saas.NewBillingService(
			pgDB.DB,
			mailer,
			cfg.SaaS.RazorpayKeyID,
			cfg.SaaS.RazorpayKeySecret,
			cfg.SaaS.RazorpayWebhookSecret,
			cfg.SaaS.PublicAppURL,
		)
		authHTTP.SetBilling(billingSvc)
	}

	// 7. Initialize Servers based on execution mode
	var srv *http.Server
	var workerSrv *http.Server
	var grpcServer *grpc.Server
	serverErrors := make(chan error, 1)

	var dbPing func(context.Context) error
	if pgDB != nil {
		dbPing = pgDB.Ping
	}
	var redisPing func(context.Context) error
	if redisClient != nil {
		redisPing = redisClient.Ping
	}

	if cfg.Mode == "combined" || cfg.Mode == "api" {
		apiHandler := api.NewHandler(serviceName, version, streamSvc, viewSvc)
		apiHandler.SetSQLCompiler(sqlCompiler)
		apiHandler.SetPlatformService(platformSvc)
		apiHandler.SetPingers(dbPing, redisPing)
		if brokerProducer != nil {
			apiHandler.SetBrokerPinger(brokerProducer.Ping)
		}
		apiHandler.SetMode(cfg.Mode, cfg.Worker.ID)

		router := api.NewSecureRouter(apiHandler, log, authHTTP, cfg.SaaS.Enabled, cfg.SaaS.CORSAllowedOrigins)
		addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
		srv = &http.Server{
			Addr:              addr,
			Handler:           router,
			ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
			ReadTimeout:       cfg.Server.ReadTimeout,
			WriteTimeout:      cfg.Server.WriteTimeout,
			IdleTimeout:       cfg.Server.IdleTimeout,
		}

		go func() {
			log.Info("HTTP server listening", "address", addr, "mode", cfg.Mode)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErrors <- err
			}
		}()

		// Start gRPC Server
		grpcServer = grpc.NewServer(serviceName, version, streamSvc, viewSvc, dbPing, redisPing, log)
		if authService != nil {
			grpcServer.SetAuthenticator(authService)
		}
		grpcAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.GRPCPort)
		go func() {
			log.Info("gRPC server listening", "address", grpcAddr, "mode", cfg.Mode)
			if err := grpcServer.Start(grpcAddr); err != nil && !errors.Is(err, net.ErrClosed) {
				log.Error("gRPC server error", "error", err)
			}
		}()
	} else if cfg.Mode == "worker" {
		// Dedicated worker mode: bind separate health and metrics port without API collisions
		workerMux := http.NewServeMux()
		workerMux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":       "ok",
				"service":      serviceName,
				"mode":         "worker",
				"worker_id":    cfg.Worker.ID,
				"is_consuming": consumerWorker != nil && consumerWorker.IsConsuming(),
				"assigned_partitions": func() []int {
					if consumerWorker != nil {
						return consumerWorker.AssignedPartitions()
					}
					return []int{}
				}(),
			})
		})
		workerMux.Handle("/metrics", metrics.Get().HTTPHandler())
		workerMux.HandleFunc("/api/v1/status", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"service":      serviceName,
				"version":      version,
				"status":       "active",
				"mode":         "worker",
				"worker_id":    cfg.Worker.ID,
				"group_id":     cfg.Broker.GroupID,
				"topic":        cfg.Broker.Topic,
				"is_consuming": consumerWorker != nil && consumerWorker.IsConsuming(),
				"assigned_partitions": func() []int {
					if consumerWorker != nil {
						return consumerWorker.AssignedPartitions()
					}
					return []int{}
				}(),
			})
		})

		workerAddr := fmt.Sprintf("0.0.0.0:%d", cfg.Worker.HealthPort)
		workerSrv = &http.Server{
			Addr:              workerAddr,
			Handler:           workerMux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       30 * time.Second,
		}

		go func() {
			log.Info("Worker health & metrics HTTP server listening", "address", workerAddr, "worker_id", cfg.Worker.ID)
			if err := workerSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErrors <- err
			}
		}()
	}

	// 8. Periodic metrics updater (DB pool stats, active entities, health)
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
				if brokerProducer != nil {
					metrics.Get().SetBrokerConnected(brokerProducer.Ping(sampleCtx) == nil)
				} else {
					metrics.Get().SetBrokerConnected(false)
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
		log.Info("shutdown signal received", "signal", sig.String(), "mode", cfg.Mode, "worker_id", cfg.Worker.ID)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		// 1. Stop accepting new HTTP and gRPC traffic
		if srv != nil {
			log.Info("stopping HTTP server")
			if err := srv.Shutdown(ctx); err != nil {
				log.Error("could not gracefully stop HTTP server", "error", err)
				_ = srv.Close()
			}
		}

		if grpcServer != nil {
			log.Info("stopping gRPC server")
			grpcServer.GracefulStop()
		}

		if workerSrv != nil {
			log.Info("stopping worker health server", "worker_id", cfg.Worker.ID)
			if err := workerSrv.Shutdown(ctx); err != nil {
				_ = workerSrv.Close()
			}
		}

		// 2. Flush and close broker producer
		if brokerProducer != nil {
			log.Info("closing Redpanda broker producer")
			_ = brokerProducer.Close()
		}

		// 3. Stop consumer worker and window cleaner
		if windowCleaner != nil {
			log.Info("stopping background window cleaner")
			windowCleaner.Stop()
		}
		if consumerWorker != nil {
			log.Info("stopping Redpanda consumer group worker", "worker_id", cfg.Worker.ID)
			_ = consumerWorker.Stop()
		}

		// 4. Close database and Redis pools last
		if pgDB != nil {
			_ = pgDB.Close()
		}
		if redisClient != nil {
			_ = redisClient.Close()
		}

		log.Info("shutdown completed successfully", "mode", cfg.Mode, "worker_id", cfg.Worker.ID)
	}
}
