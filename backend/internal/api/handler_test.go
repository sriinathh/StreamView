package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

func setupTestRouter() http.Handler {
	streamEngine := engine.NewEngine()
	repo := repository.NewInMemoryStreamRepository()
	ingestSvc := ingest.NewIngestionService(repo)
	streamSvc := services.NewStreamService(repo, ingestSvc, streamEngine)
	viewSvc := services.NewViewService(streamEngine, repo, ingestSvc)

	handler := NewHandler("streamview", "0.1.0", streamSvc, viewSvc)
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(handler, discardLogger)
}

func TestHealthEndpoint(t *testing.T) {
	router := setupTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status code %d, got %d", http.StatusOK, rr.Code)
	}

	var resp HealthResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response JSON: %v", err)
	}

	if resp.Status != "ok" || resp.Service != "streamview" {
		t.Errorf("unexpected health response: %+v", resp)
	}
}

func TestStatusEndpoint(t *testing.T) {
	router := setupTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status code %d, got %d", http.StatusOK, rr.Code)
	}

	var resp StatusResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response JSON: %v", err)
	}

	if resp.Service != "streamview" || resp.Status != "ok" || resp.Version != "0.1.0" {
		t.Errorf("unexpected status response: %+v", resp)
	}
}

func TestStreamsAndMaterializedViewsFullLifecycle(t *testing.T) {
	router := setupTestRouter()

	// 1. Initial streams and views should be empty arrays
	req := httptest.NewRequest(http.MethodGet, "/api/v1/streams", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if strings.TrimSpace(rr.Body.String()) != "[]" {
		t.Fatalf("expected empty streams array, got %s", rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/views", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if strings.TrimSpace(rr.Body.String()) != "[]" {
		t.Fatalf("expected empty views array, got %s", rr.Body.String())
	}

	// 2. Create Stream
	createStreamPayload := models.CreateStreamRequest{
		Name: "orders",
		Fields: []models.StreamField{
			{Name: "user_id", Type: "string", Required: true},
			{Name: "amount", Type: "float", Required: true},
		},
	}
	body, _ := json.Marshal(createStreamPayload)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/streams", bytes.NewReader(body))
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/streams expected 201, got %d", rr.Code)
	}
	var createdStream models.Stream
	_ = json.Unmarshal(rr.Body.Bytes(), &createdStream)

	// 3. Ingest two historical events for Alice
	event1, _ := json.Marshal(map[string]any{"user_id": "alice", "amount": 100.0})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/streams/"+createdStream.ID+"/events", bytes.NewReader(event1))
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("ingest event 1 failed: %d", rr.Code)
	}

	event2, _ := json.Marshal(map[string]any{"user_id": "alice", "amount": 200.0})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/streams/"+createdStream.ID+"/events", bytes.NewReader(event2))
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("ingest event 2 failed: %d", rr.Code)
	}

	// 4. Create Materialized View (should bootstrap from the 2 existing Alice events)
	createViewPayload := models.CreateViewRequest{
		Name:     "user_order_stats",
		StreamID: createdStream.ID,
		GroupBy:  "user_id",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "order_count"},
			{Function: "sum", Field: "amount", As: "total_amount"},
			{Function: "avg", Field: "amount", As: "avg_amount"},
			{Function: "min", Field: "amount", As: "min_amount"},
			{Function: "max", Field: "amount", As: "max_amount"},
		},
	}
	vBody, _ := json.Marshal(createViewPayload)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/views", bytes.NewReader(vBody))
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/views expected 201, got %d (%s)", rr.Code, rr.Body.String())
	}
	var createdView models.View
	_ = json.Unmarshal(rr.Body.Bytes(), &createdView)

	// 5. Query view data after bootstrap: Alice should have count=2, sum=300, avg=150, min=100, max=200
	req = httptest.NewRequest(http.MethodGet, "/api/v1/views/"+createdView.ID+"/data", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/views/{id}/data expected 200, got %d", rr.Code)
	}
	var viewData models.ViewDataResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &viewData)

	if viewData.TotalRows != 1 {
		t.Fatalf("expected 1 row for Alice, got %d", viewData.TotalRows)
	}
	aliceRow := viewData.Rows[0]
	if aliceRow["user_id"] != "alice" || aliceRow["order_count"].(float64) != 2 || aliceRow["total_amount"].(float64) != 300 {
		t.Fatalf("unexpected bootstrapped Alice row: %+v", aliceRow)
	}

	// 6. Ingest event 3 for Bob (live stream processing)
	event3, _ := json.Marshal(map[string]any{"user_id": "bob", "amount": 50.0})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/streams/"+createdStream.ID+"/events", bytes.NewReader(event3))
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusAccepted {
		t.Fatalf("ingest event 3 failed: %d", rr.Code)
	}

	// Ingest event 4 for Alice (live incremental update: amount 300)
	event4, _ := json.Marshal(map[string]any{"user_id": "alice", "amount": 300.0})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/streams/"+createdStream.ID+"/events", bytes.NewReader(event4))
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	// 7. Query view data again: now 2 rows (Alice count=3 sum=600 avg=200; Bob count=1 sum=50)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/views/"+createdView.ID+"/data", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	_ = json.Unmarshal(rr.Body.Bytes(), &viewData)
	if viewData.TotalRows != 2 {
		t.Fatalf("expected 2 rows (alice and bob), got %d", viewData.TotalRows)
	}

	// 8. Verify status reports active_streams = 1 and active_views = 1
	req = httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	var statusResp StatusResponse
	_ = json.Unmarshal(rr.Body.Bytes(), &statusResp)
	if statusResp.ActiveStreams != 1 || statusResp.ActiveViews != 1 {
		t.Errorf("expected 1 stream and 1 view, got %+v", statusResp)
	}

	// 9. Delete view
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/views/"+createdView.ID, nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/views/{id} expected 200, got %d", rr.Code)
	}

	// 10. Query deleted view should return 404
	req = httptest.NewRequest(http.MethodGet, "/api/v1/views/"+createdView.ID+"/data", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404 for deleted view, got %d", rr.Code)
	}
}
