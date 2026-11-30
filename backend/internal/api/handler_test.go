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
	eventRepo := repository.NewInMemoryEventRepository()
	ingestSvc.SetEventRepository(eventRepo)
	streamSvc := services.NewStreamService(repo, ingestSvc, streamEngine)
	streamSvc.SetEventRepository(eventRepo)
	streamSvc.SetEventRepository(eventRepo)
	viewSvc := services.NewViewService(streamEngine, repo, ingestSvc)

	handler := NewHandler("streamview", "0.1.0", streamSvc, viewSvc)
	handler.SetPlatformService(services.NewPlatformService(repository.NewInMemoryPlatformRepository(), streamSvc))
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

func TestObservabilityEndpoint(t *testing.T) {
	router := setupTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/observability", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status code %d, got %d", http.StatusOK, rr.Code)
	}

	var response ObservabilityResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode observability response: %v", err)
	}
	if response.Status.Service != "streamview" {
		t.Errorf("unexpected embedded status: %+v", response.Status)
	}
	if response.CollectedAt.IsZero() {
		t.Error("expected collected_at timestamp")
	}
	if response.Metrics == nil {
		t.Fatal("expected metrics map")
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

func TestStreamEventStatsEndpointReportsAllEvents(t *testing.T) {
	router := setupTestRouter()
	body, err := json.Marshal(models.CreateStreamRequest{Name: "metrics-test"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/streams", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create stream failed: %d (%s)", rr.Code, rr.Body.String())
	}
	var stream models.Stream
	if err := json.Unmarshal(rr.Body.Bytes(), &stream); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 101; i++ {
		req = httptest.NewRequest(
			http.MethodPost,
			"/api/v1/streams/"+stream.ID+"/events",
			strings.NewReader(`{"payload":{"sequence":1}}`),
		)
		rr = httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != http.StatusAccepted {
			t.Fatalf("ingest event %d failed: %d (%s)", i, rr.Code, rr.Body.String())
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/streams/"+stream.ID+"/metrics", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET stream metrics failed: %d (%s)", rr.Code, rr.Body.String())
	}
	var stats models.StreamEventStats
	if err := json.Unmarshal(rr.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.EventCount != 101 {
		t.Errorf("expected 101 total events, got %d", stats.EventCount)
	}
	if stats.EventsLastMinute != 101 {
		t.Errorf("expected 101 events in the last minute, got %d", stats.EventsLastMinute)
	}
	if stats.LastEventAt == nil {
		t.Error("expected last_event_at to be set")
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/streams/"+stream.ID+"/events", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	var events []models.Event
	if err := json.Unmarshal(rr.Body.Bytes(), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 100 {
		t.Errorf("expected event history to remain limited to 100, got %d", len(events))
	}
}

func TestDeleteStreamRemovesDependentViews(t *testing.T) {
	router := setupTestRouter()
	streamBody, err := json.Marshal(models.CreateStreamRequest{Name: "cascade-test"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/streams", bytes.NewReader(streamBody))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create stream failed: %d (%s)", rr.Code, rr.Body.String())
	}
	var stream models.Stream
	if err := json.Unmarshal(rr.Body.Bytes(), &stream); err != nil {
		t.Fatal(err)
	}

	viewBody, err := json.Marshal(models.CreateViewRequest{
		Name:     "cascade-test-view",
		StreamID: stream.ID,
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "event_count"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/views", bytes.NewReader(viewBody))
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create view failed: %d (%s)", rr.Code, rr.Body.String())
	}
	var view models.View
	if err := json.Unmarshal(rr.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/streams/"+stream.ID, nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("delete stream failed: %d (%s)", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/views/"+view.ID, nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Errorf("expected dependent view to be deleted, got status %d", rr.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/streams/"+stream.ID+"/metrics", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Errorf("expected deleted stream metrics to return 404, got status %d", rr.Code)
	}
}

func TestFrontendAPIContractsAndAdvancedPlatformRoutes(t *testing.T) {
	router := setupTestRouter()
	doRequest := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}

	streamBody := `{"name":"web-events","fields":[{"name":"user_id","type":"string","required":true}]}`
	streamResponse := doRequest(http.MethodPost, "/api/v1/streams", streamBody)
	if streamResponse.Code != http.StatusCreated {
		t.Fatalf("create stream: expected 201, got %d: %s", streamResponse.Code, streamResponse.Body.String())
	}
	var stream models.Stream
	if err := json.Unmarshal(streamResponse.Body.Bytes(), &stream); err != nil {
		t.Fatal(err)
	}

	ingestResponse := doRequest(http.MethodPost, "/api/v1/streams/"+stream.ID+"/events", `{"payload":{"user_id":"alice"}}`)
	if ingestResponse.Code != http.StatusAccepted {
		t.Fatalf("wrapped event ingestion: expected 202, got %d: %s", ingestResponse.Code, ingestResponse.Body.String())
	}
	eventsResponse := doRequest(http.MethodGet, "/api/v1/streams/"+stream.ID+"/events", "")
	var events []models.Event
	if err := json.Unmarshal(eventsResponse.Body.Bytes(), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || string(events[0].Payload) != `{"user_id":"alice"}` {
		t.Fatalf("expected unwrapped event payload, got %+v", events)
	}

	rejected := doRequest(http.MethodPost, "/api/v1/streams/"+stream.ID+"/events", `{"payload":{"other":"value"}}`)
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("invalid event: expected 400, got %d", rejected.Code)
	}
	dlqResponse := doRequest(http.MethodGet, "/api/v1/dlq", "")
	var deadLetters []models.DeadLetterEvent
	if err := json.Unmarshal(dlqResponse.Body.Bytes(), &deadLetters); err != nil {
		t.Fatal(err)
	}
	if len(deadLetters) != 1 || deadLetters[0].Category != "schema_validation" {
		t.Fatalf("expected one schema-validation DLQ event, got %+v", deadLetters)
	}
	retryResponse := doRequest(http.MethodPost, "/api/v1/dlq/retry", `{"id":"`+deadLetters[0].ID+`"}`)
	if retryResponse.Code != http.StatusUnprocessableEntity {
		t.Fatalf("retry of still-invalid event: expected 422, got %d: %s", retryResponse.Code, retryResponse.Body.String())
	}
	dlqAfterRetry := doRequest(http.MethodGet, "/api/v1/dlq", "")
	if err := json.Unmarshal(dlqAfterRetry.Body.Bytes(), &deadLetters); err != nil {
		t.Fatal(err)
	}
	if len(deadLetters) != 1 || deadLetters[0].Attempts != 1 || deadLetters[0].Status != "failed" {
		t.Fatalf("expected retry attempt to be persisted, got %+v", deadLetters)
	}

	schemaResponse := doRequest(http.MethodPost, "/api/v1/schemas", `{"name":"web-event","definition":{"type":"object","required":["user_id"],"properties":{"user_id":{"type":"string"}}}}`)
	if schemaResponse.Code != http.StatusCreated {
		t.Fatalf("register schema: expected 201, got %d: %s", schemaResponse.Code, schemaResponse.Body.String())
	}
	validation := doRequest(http.MethodPost, "/api/v1/schemas/web-event/validate", `{"payload":{"user_id":42}}`)
	if validation.Code != http.StatusOK || !strings.Contains(validation.Body.String(), `"valid":false`) {
		t.Fatalf("expected schema validation failure response, got %d: %s", validation.Code, validation.Body.String())
	}

	pipelineCheck := doRequest(http.MethodPost, "/api/v1/pipelines/validate", `{"nodes":[{"id":"source","label":"Event Source"},{"id":"sink","label":"Materialized View"}]}`)
	if pipelineCheck.Code != http.StatusOK || !strings.Contains(pipelineCheck.Body.String(), `"valid":true`) {
		t.Fatalf("expected valid pipeline response, got %d: %s", pipelineCheck.Code, pipelineCheck.Body.String())
	}
	pipelineSave := doRequest(http.MethodPost, "/api/v1/pipelines", `{"id":"default","nodes":[{"id":"source","label":"Event Source"},{"id":"sink","label":"Materialized View"}]}`)
	if pipelineSave.Code != http.StatusOK {
		t.Fatalf("save pipeline: expected 200, got %d: %s", pipelineSave.Code, pipelineSave.Body.String())
	}

	replay := doRequest(http.MethodPost, "/api/v1/replay", `{"stream_id":"`+stream.ID+`","from_offset":0,"to_offset":-1,"speed":"2x"}`)
	if replay.Code != http.StatusAccepted {
		t.Fatalf("start replay: expected 202, got %d: %s", replay.Code, replay.Body.String())
	}
}
