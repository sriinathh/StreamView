package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"testing"

	pb "github.com/sriinathh/streamview/api/proto/v1"
	"github.com/sriinathh/streamview/internal/engine"
	grpcServer "github.com/sriinathh/streamview/internal/grpc"
	"github.com/sriinathh/streamview/internal/ingest"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/sqlparser"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestSQLCompilerContinuousDDLAndQuery(t *testing.T) {
	streamEngine := engine.NewEngine()
	streamRepo := repository.NewInMemoryStreamRepository()
	ingestSvc := ingest.NewIngestionService(streamRepo)
	streamSvc := services.NewStreamService(streamRepo, ingestSvc, streamEngine)
	viewSvc := services.NewViewService(streamEngine, streamRepo, ingestSvc)

	compiler := sqlparser.NewCompiler(streamRepo, nil, viewSvc)

	ctx := context.Background()

	// 1. Create source stream
	stream, err := streamSvc.CreateStream(ctx, models.CreateStreamRequest{
		Name: "clicks_stream",
		Fields: []models.StreamField{
			{Name: "page", Type: "string", Required: true},
			{Name: "duration", Type: "float", Required: true},
		},
	})
	if err != nil {
		t.Fatalf("Failed to create stream: %v", err)
	}

	// 2. Ingest 3 events into stream
	_, _ = streamSvc.IngestEvent(ctx, stream.ID, []byte(`{"page":"/home","duration":10.0}`))
	_, _ = streamSvc.IngestEvent(ctx, stream.ID, []byte(`{"page":"/home","duration":30.0}`))
	_, _ = streamSvc.IngestEvent(ctx, stream.ID, []byte(`{"page":"/home","duration":50.0}`))

	// 3. Compile and Execute continuous DDL
	ddl := `
		CREATE MATERIALIZED VIEW page_performance
		WITH (description = 'Continuous performance stats per page')
		AS SELECT
			page,
			COUNT(*) AS view_count,
			SUM(duration) AS total_duration,
			AVG(duration) AS avg_duration,
			MAX(duration) AS max_duration
		FROM clicks_stream
		GROUP BY page;
	`
	ddlRes, err := compiler.CompileAndExecute(ctx, ddl)
	if err != nil {
		t.Fatalf("DDL compilation failed: %v", err)
	}
	if ddlRes.View == nil || ddlRes.View.Name != "page_performance" {
		t.Fatalf("Unexpected view result: %+v", ddlRes)
	}

	// 4. Execute ad-hoc SQL query against the materialized view
	selectSQL := `SELECT page, view_count, total_duration, avg_duration, max_duration FROM page_performance WHERE page = '/home';`
	queryRes, err := compiler.CompileAndExecute(ctx, selectSQL)
	if err != nil {
		t.Fatalf("SELECT execution failed: %v", err)
	}

	if queryRes.Data == nil || queryRes.Data.TotalRows != 1 {
		t.Fatalf("Expected 1 row, got %+v", queryRes.Data)
	}

	row := queryRes.Data.Rows[0]
	if row["page"] != "/home" {
		t.Errorf("Expected page '/home', got %v", row["page"])
	}
	if row["view_count"].(int64) != 3 {
		t.Errorf("Expected count 3, got %v", row["view_count"])
	}
	if row["total_duration"].(float64) != 90.0 {
		t.Errorf("Expected sum 90.0, got %v", row["total_duration"])
	}
	if row["avg_duration"].(float64) != 30.0 {
		t.Errorf("Expected avg 30.0, got %v", row["avg_duration"])
	}
	if row["max_duration"].(float64) != 50.0 {
		t.Errorf("Expected max 50.0, got %v", row["max_duration"])
	}
}

func TestGRPCServerUnaryAndStreamingIngestion(t *testing.T) {
	streamEngine := engine.NewEngine()
	streamRepo := repository.NewInMemoryStreamRepository()
	ingestSvc := ingest.NewIngestionService(streamRepo)
	streamSvc := services.NewStreamService(streamRepo, ingestSvc, streamEngine)
	viewSvc := services.NewViewService(streamEngine, streamRepo, ingestSvc)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Setup in-memory gRPC buffer listener
	bufferSize := 1024 * 1024
	lis := bufconn.Listen(bufferSize)

	server := grpcServer.NewServer("streamview", "0.1.0", streamSvc, viewSvc, nil, nil, log)

	go func() {
		_ = server.StartWithListener(lis)
	}()
	defer server.GracefulStop()

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("Failed to dial bufnet: %v", err)
	}
	defer conn.Close()

	client := pb.NewStreamViewServiceClient(conn)

	// 1. Test HealthCheck RPC
	hResp, err := client.HealthCheck(ctx, &pb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("HealthCheck RPC failed: %v", err)
	}
	if hResp.Status != "ok" || hResp.Service != "streamview" {
		t.Errorf("Unexpected health response: %+v", hResp)
	}

	// 2. Test CreateStream RPC
	strmResp, err := client.CreateStream(ctx, &pb.CreateStreamRequest{
		Name:        "grpc_iot_stream",
		Description: "High-speed IoT stream via gRPC",
		Source:      "grpc-sensor-hub",
		Fields: []*pb.StreamField{
			{Name: "sensor_id", Type: "string", Required: true},
			{Name: "val", Type: "float", Required: true},
		},
	})
	if err != nil {
		t.Fatalf("CreateStream RPC failed: %v", err)
	}
	if strmResp.Name != "grpc_iot_stream" {
		t.Errorf("Expected stream name 'grpc_iot_stream', got %s", strmResp.Name)
	}

	// 3. Test High-Throughput Client-Streaming RPC (StreamEvents)
	streamClient, err := client.StreamEvents(ctx)
	if err != nil {
		t.Fatalf("Failed to open StreamEvents client: %v", err)
	}

	const eventCount = 20
	for i := 1; i <= eventCount; i++ {
		payload, _ := json.Marshal(map[string]any{
			"sensor_id": "sensor_01",
			"val":       float64(i * 10),
		})
		if err := streamClient.Send(&pb.StreamEventsRequest{
			StreamId:    strmResp.Id,
			PayloadJson: payload,
		}); err != nil {
			t.Fatalf("Failed to send event %d: %v", i, err)
		}
	}

	summary, err := streamClient.CloseAndRecv()
	if err != nil {
		t.Fatalf("Failed to receive stream summary: %v", err)
	}

	if summary.TotalAccepted != eventCount {
		t.Errorf("Expected %d events accepted, got %d", eventCount, summary.TotalAccepted)
	}
	if summary.TotalRejected != 0 {
		t.Errorf("Expected 0 events rejected, got %d", summary.TotalRejected)
	}
	fmt.Printf("gRPC streaming ingested %d events in %s\n", summary.TotalAccepted, summary.Duration)
}
