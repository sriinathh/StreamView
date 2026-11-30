package services

import (
	"context"
	"strings"
	"testing"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
)

func TestSchemaValidationUsesLatestRegisteredVersion(t *testing.T) {
	service := NewPlatformService(repository.NewInMemoryPlatformRepository(), nil)
	ctx := context.Background()

	first, err := service.RegisterSchema(ctx, "orders", `{"type":"object"}`)
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 {
		t.Fatalf("first schema version = %d, want 1", first.Version)
	}
	second, err := service.RegisterSchema(ctx, "orders", `{"type":"object","required":["order_id"],"properties":{"order_id":{"type":"string"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != 2 {
		t.Fatalf("second schema version = %d, want 2", second.Version)
	}

	issues, err := service.ValidatePayload(ctx, "orders", []byte(`{"order_id":42}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], "expected string") {
		t.Fatalf("expected latest schema's type constraint, got %v", issues)
	}

	issues, err = service.ValidatePayload(ctx, "orders", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || !strings.Contains(issues[0], "required property") {
		t.Fatalf("expected required-property violation, got %v", issues)
	}
}

func TestPipelineValidationRequiresSourceOutputAndUniqueIDs(t *testing.T) {
	valid := &models.Pipeline{Nodes: []models.PipelineNode{
		{ID: "source", Label: "Event Source"},
		{ID: "sink", Label: "Materialized View"},
	}}
	if issues := ValidatePipeline(valid); len(issues) != 0 {
		t.Fatalf("valid pipeline returned issues: %v", issues)
	}

	invalid := &models.Pipeline{Nodes: []models.PipelineNode{
		{ID: "same", Label: "Transform"},
		{ID: "same", Label: "Transform"},
	}}
	issues := ValidatePipeline(invalid)
	if len(issues) < 2 {
		t.Fatalf("expected source/output and duplicate ID errors, got %v", issues)
	}
}
