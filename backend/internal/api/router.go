package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/sriinathh/streamview/internal/metrics"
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// NewRouter registers endpoints and applies basic middlewares.
func NewRouter(handler *APIHandler, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	// Health check routes
	mux.HandleFunc("GET /healthz", handler.HealthCheck)
	mux.HandleFunc("GET /health", handler.HealthCheck)
	mux.HandleFunc("GET /api/v1/health", handler.HealthCheck)

	// Status route
	mux.HandleFunc("GET /api/v1/status", handler.GetStatus)

	// Prometheus Metrics endpoint
	mux.Handle("GET /metrics", metrics.Get().HTTPHandler())

	// Streams endpoints
	mux.HandleFunc("GET /api/v1/streams", handler.GetStreams)
	mux.HandleFunc("POST /api/v1/streams", handler.CreateStream)
	mux.HandleFunc("GET /api/v1/streams/{id}", handler.GetStreamByID)
	mux.HandleFunc("DELETE /api/v1/streams/{id}", handler.DeleteStream)

	// Event ingestion endpoints
	mux.HandleFunc("POST /api/v1/streams/{id}/events", handler.IngestEvent)
	mux.HandleFunc("GET /api/v1/streams/{id}/events", handler.GetStreamEvents)

	// Materialized Views endpoints
	mux.HandleFunc("GET /api/v1/views", handler.GetViews)
	mux.HandleFunc("POST /api/v1/views", handler.CreateView)
	mux.HandleFunc("GET /api/v1/views/{id}", handler.GetViewByID)
	mux.HandleFunc("DELETE /api/v1/views/{id}", handler.DeleteView)
	mux.HandleFunc("GET /api/v1/views/{id}/data", handler.GetViewData)

	// SQL Query endpoints
	mux.HandleFunc("POST /api/v1/query/execute", handler.ExecuteQuery)
	mux.HandleFunc("POST /api/v1/query/compile", handler.CompileQuery)

	// Apply middleware stack
	var h http.Handler = mux
	h = corsMiddleware(h)
	h = loggingMiddleware(h, logger)
	h = recoveryMiddleware(h, logger)

	return h
}
