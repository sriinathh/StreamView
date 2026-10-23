package tests

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sriinathh/streamview/internal/api"
	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

func TestServerEndpointsIntegration(t *testing.T) {
	streamEngine := engine.NewEngine()
	repo := repository.NewInMemoryStreamRepository()
	ingestSvc := ingest.NewIngestionService(repo)
	streamSvc := services.NewStreamService(repo, ingestSvc, streamEngine)
	viewSvc := services.NewViewService(streamEngine, repo, ingestSvc)

	handler := api.NewHandler("streamview", "0.1.0", streamSvc, viewSvc)
	router := api.NewRouter(handler, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(router)
	defer ts.Close()

	// 1. Test /health
	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health expected 200, got %d", resp.StatusCode)
	}

	var healthResp api.HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&healthResp); err != nil {
		t.Fatalf("failed to decode health response: %v", err)
	}
	if healthResp.Status != "ok" || healthResp.Service != "streamview" {
		t.Errorf("unexpected health response: %+v", healthResp)
	}

	// 2. Test /api/v1/status
	resp, err = http.Get(ts.URL + "/api/v1/status")
	if err != nil {
		t.Fatalf("GET /api/v1/status failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/status expected 200, got %d", resp.StatusCode)
	}

	// 3. Test /api/v1/streams (empty array initially)
	resp, err = http.Get(ts.URL + "/api/v1/streams")
	if err != nil {
		t.Fatalf("GET /api/v1/streams failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if string(body) != "[]\n" && string(body) != "[]" {
		t.Errorf("expected empty array for streams, got %s", string(body))
	}

	// 4. Test POST /api/v1/streams (create stream)
	createStreamReq := models.CreateStreamRequest{
		Name:        "sensor-readings",
		Description: "IoT temperature sensor events",
		Fields: []models.StreamField{
			{Name: "sensor_id", Type: "string", Required: true},
			{Name: "temperature", Type: "float", Required: true},
		},
	}
	reqBytes, _ := json.Marshal(createStreamReq)
	postResp, err := http.Post(ts.URL+"/api/v1/streams", "application/json", bytes.NewReader(reqBytes))
	if err != nil {
		t.Fatalf("POST /api/v1/streams failed: %v", err)
	}
	defer postResp.Body.Close()

	if postResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/streams expected 201, got %d", postResp.StatusCode)
	}

	var createdStream models.Stream
	_ = json.NewDecoder(postResp.Body).Decode(&createdStream)

	// 5. Test POST /api/v1/views (create materialized view on stream)
	createViewReq := models.CreateViewRequest{
		Name:     "sensor_stats",
		StreamID: createdStream.ID,
		GroupBy:  "sensor_id",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "reading_count"},
			{Function: "avg", Field: "temperature", As: "avg_temp"},
			{Function: "max", Field: "temperature", As: "max_temp"},
		},
	}
	vBytes, _ := json.Marshal(createViewReq)
	vResp, err := http.Post(ts.URL+"/api/v1/views", "application/json", bytes.NewReader(vBytes))
	if err != nil {
		t.Fatalf("POST /api/v1/views failed: %v", err)
	}
	defer vResp.Body.Close()

	if vResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/views expected 201, got %d", vResp.StatusCode)
	}

	var createdView models.View
	_ = json.NewDecoder(vResp.Body).Decode(&createdView)

	// 6. Test POST /api/v1/streams/{id}/events (ingest 2 events)
	event1, _ := json.Marshal(map[string]any{"sensor_id": "sensor_A", "temperature": 20.0})
	_, _ = http.Post(ts.URL+"/api/v1/streams/"+createdStream.ID+"/events", "application/json", bytes.NewReader(event1))

	event2, _ := json.Marshal(map[string]any{"sensor_id": "sensor_A", "temperature": 30.0})
	_, _ = http.Post(ts.URL+"/api/v1/streams/"+createdStream.ID+"/events", "application/json", bytes.NewReader(event2))

	// 7. Test GET /api/v1/views/{id}/data (verify real-time aggregation: avg=25, max=30, count=2)
	dataResp, err := http.Get(ts.URL + "/api/v1/views/" + createdView.ID + "/data")
	if err != nil {
		t.Fatalf("GET /api/v1/views/{id}/data failed: %v", err)
	}
	defer dataResp.Body.Close()

	if dataResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/views/{id}/data expected 200, got %d", dataResp.StatusCode)
	}

	var viewData models.ViewDataResponse
	_ = json.NewDecoder(dataResp.Body).Decode(&viewData)

	if viewData.TotalRows != 1 {
		t.Fatalf("expected 1 sensor row, got %d", viewData.TotalRows)
	}

	row := viewData.Rows[0]
	if row["sensor_id"] != "sensor_A" || row["reading_count"].(float64) != 2 || row["avg_temp"].(float64) != 25.0 || row["max_temp"].(float64) != 30.0 {
		t.Errorf("unexpected materialized view data row: %+v", row)
	}
}
