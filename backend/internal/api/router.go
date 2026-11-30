package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/saas"
)

// responseWriterInterceptor intercepts StatusCode to log responses accurately.
type responseWriterInterceptor struct {
	http.ResponseWriter
	statusCode int
}

func (w *responseWriterInterceptor) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}

func loggingMiddleware(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &responseWriterInterceptor{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(rw, r)

		logger.Info("HTTP request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rw.statusCode,
			"remote_addr", r.RemoteAddr,
			"duration", time.Since(start).String(),
		)
	})
}

func recoveryMiddleware(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error("panic recovered", "error", rec)
				http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return corsMiddlewareWithOrigins(next, nil, false)
}

func corsMiddlewareWithOrigins(next http.Handler, origins []string, allowCredentials bool) http.Handler {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		if value := strings.TrimSpace(origin); value != "" {
			allowed[value] = struct{}{}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if len(allowed) == 0 {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else if _, ok := allowed[origin]; ok {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			if allowCredentials {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key, X-Idempotency-Key")
		w.Header().Set("Access-Control-Max-Age", "600")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// NewRouter registers endpoints and applies basic middlewares.
func NewRouter(handler *APIHandler, logger *slog.Logger) http.Handler {
	return NewSecureRouter(handler, logger, nil, false, nil)
}

// NewSecureRouter preserves the existing routes while optionally applying session authentication.
func NewSecureRouter(handler *APIHandler, logger *slog.Logger, auth *saas.HTTPHandler, requireAuth bool, corsOrigins []string) http.Handler {
	mux := http.NewServeMux()
	apiMux := http.NewServeMux()

	// Health check routes
	mux.HandleFunc("GET /healthz", handler.HealthCheck)
	mux.HandleFunc("GET /health", handler.HealthCheck)
	mux.HandleFunc("GET /api/v1/health", handler.HealthCheck)

	if auth != nil {
		auth.Mount(mux)
		auth.MountBilling(mux, apiMux)
		apiMux.HandleFunc("GET /api/v1/account", auth.Account)
		handler.SetQuotaChecker(auth.CheckQuota)
	}
	writeRoute := func(next http.Handler) http.Handler {
		if requireAuth && auth != nil {
			return auth.RequireRoles(next, "owner", "admin", "member")
		}
		return next
	}

	// Status route
	apiMux.HandleFunc("GET /api/v1/status", handler.GetStatus)
	apiMux.HandleFunc("GET /api/v1/observability", handler.GetObservability)
	apiMux.HandleFunc("GET /api/v1/insights", handler.GetInsights)

	// Prometheus Metrics endpoint
	mux.Handle("GET /metrics", metrics.Get().HTTPHandler())

	// Streams endpoints
	apiMux.HandleFunc("GET /api/v1/streams", handler.GetStreams)
	apiMux.Handle("POST /api/v1/streams", writeRoute(http.HandlerFunc(handler.CreateStream)))
	apiMux.HandleFunc("GET /api/v1/streams/{id}", handler.GetStreamByID)
	apiMux.Handle("DELETE /api/v1/streams/{id}", writeRoute(http.HandlerFunc(handler.DeleteStream)))

	// Event ingestion endpoints
	apiMux.Handle("POST /api/v1/streams/{id}/events", writeRoute(http.HandlerFunc(handler.IngestEvent)))
	apiMux.HandleFunc("GET /api/v1/streams/{id}/events", handler.GetStreamEvents)
	apiMux.HandleFunc("GET /api/v1/streams/{id}/metrics", handler.GetStreamEventStats)
	apiMux.HandleFunc("GET /api/v1/streams/{id}/watermark", handler.GetStreamWatermark)

	// Materialized Views endpoints
	apiMux.HandleFunc("GET /api/v1/views", handler.GetViews)
	apiMux.Handle("POST /api/v1/views", writeRoute(http.HandlerFunc(handler.CreateView)))
	apiMux.HandleFunc("GET /api/v1/views/{id}", handler.GetViewByID)
	apiMux.Handle("DELETE /api/v1/views/{id}", writeRoute(http.HandlerFunc(handler.DeleteView)))
	apiMux.HandleFunc("GET /api/v1/views/{id}/data", handler.GetViewData)

	// SQL Query endpoints
	apiMux.Handle("POST /api/v1/query/execute", writeRoute(http.HandlerFunc(handler.ExecuteQuery)))
	apiMux.HandleFunc("POST /api/v1/query/compile", handler.CompileQuery)

	// Advanced platform endpoints
	apiMux.HandleFunc("GET /api/v1/schemas", handler.ListSchemas)
	apiMux.Handle("POST /api/v1/schemas", writeRoute(http.HandlerFunc(handler.RegisterSchema)))
	apiMux.HandleFunc("POST /api/v1/schemas/{name}/validate", handler.ValidateSchemaPayload)
	apiMux.HandleFunc("GET /api/v1/pipelines", handler.ListPipelines)
	apiMux.Handle("POST /api/v1/pipelines", writeRoute(http.HandlerFunc(handler.SavePipeline)))
	apiMux.HandleFunc("POST /api/v1/pipelines/validate", handler.ValidatePipeline)
	apiMux.HandleFunc("GET /api/v1/dlq", handler.ListDeadLetters)
	apiMux.Handle("POST /api/v1/dlq/retry", writeRoute(http.HandlerFunc(handler.RetryDeadLetter)))
	apiMux.Handle("POST /api/v1/replay", writeRoute(http.HandlerFunc(handler.StartReplay)))
	apiMux.HandleFunc("GET /api/v1/replay/{id}", handler.GetReplay)
	apiMux.Handle("POST /api/v1/replay/{id}/stop", writeRoute(http.HandlerFunc(handler.StopReplay)))
	if requireAuth {
		if auth == nil {
			mux.Handle("/api/v1/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "authentication is not configured", http.StatusServiceUnavailable)
			}))
		} else {
			mux.Handle("/api/v1/", auth.RequireAuth(apiMux))
		}
	} else {
		mux.Handle("/api/v1/", apiMux)
	}

	// Apply middleware stack
	var h http.Handler = mux
	h = corsMiddlewareWithOrigins(h, corsOrigins, requireAuth)
	h = securityHeadersMiddleware(h)
	h = loggingMiddleware(h, logger)
	h = recoveryMiddleware(h, logger)

	return h
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		next.ServeHTTP(w, r)
	})
}
