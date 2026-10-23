package sqlparser

import (
	"context"
	"fmt"
	"strings"

	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

// SQLQueryResult encapsulates the outcome of executing a SQL statement.
type SQLQueryResult struct {
	StatementType string                   `json:"statement_type"`
	View          *models.View             `json:"view,omitempty"`
	Data          *models.ViewDataResponse `json:"data,omitempty"`
	Message       string                   `json:"message,omitempty"`
}

// Compiler compiles and executes SQL continuous queries against the StreamView engine.
type Compiler struct {
	streamRepo  repository.StreamRepository
	viewRepo    repository.ViewRepository
	viewService *services.ViewService
}

// NewCompiler initializes a SQL compiler.
func NewCompiler(streamRepo repository.StreamRepository, viewRepo repository.ViewRepository, viewSvc *services.ViewService) *Compiler {
	return &Compiler{
		streamRepo:  streamRepo,
		viewRepo:    viewRepo,
		viewService: viewSvc,
	}
}

// CompileAndExecute parses and executes a SQL query against the engine.
func (c *Compiler) CompileAndExecute(ctx context.Context, sqlStr string) (*SQLQueryResult, error) {
	parsed, err := ParseSQL(sqlStr)
	if err != nil {
		return nil, fmt.Errorf("SQL parse error: %w", err)
	}

	switch parsed.Type {
	case StatementTypeCreateView:
		return c.executeCreateView(ctx, parsed.CreateView)
	case StatementTypeSelect:
		return c.executeSelect(ctx, parsed.Select)
	default:
		return nil, fmt.Errorf("unsupported statement type: %s", parsed.Type)
	}
}

func (c *Compiler) executeCreateView(ctx context.Context, stmt *CreateMaterializedViewStmt) (*SQLQueryResult, error) {
	// 1. Resolve Stream by Name
	stream, err := c.streamRepo.GetByName(ctx, stmt.StreamName)
	if err != nil {
		return nil, fmt.Errorf("referenced stream '%s' not found", stmt.StreamName)
	}

	// 2. Validate field existence if stream has defined fields
	if len(stream.Fields) > 0 {
		fieldMap := make(map[string]bool)
		for _, f := range stream.Fields {
			fieldMap[f.Name] = true
		}

		if stmt.GroupBy != "" && !fieldMap[stmt.GroupBy] {
			return nil, fmt.Errorf("group by column '%s' does not exist in stream '%s'", stmt.GroupBy, stmt.StreamName)
		}

		for _, agg := range stmt.Aggregates {
			if agg.Field != "" && !fieldMap[agg.Field] {
				return nil, fmt.Errorf("aggregate field '%s' does not exist in stream '%s'", agg.Field, stmt.StreamName)
			}
		}
	}

	// 3. Convert to models.CreateViewRequest
	req := stmt.ToCreateViewRequest(stream.ID)

	// 4. Create Materialized View
	view, err := c.viewService.CreateView(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create materialized view: %w", err)
	}

	return &SQLQueryResult{
		StatementType: string(StatementTypeCreateView),
		View:          view,
		Message:       fmt.Sprintf("Materialized view '%s' created successfully on stream '%s'", view.Name, stream.Name),
	}, nil
}

func (c *Compiler) executeSelect(ctx context.Context, stmt *SelectStmt) (*SQLQueryResult, error) {
	// 1. Resolve View by Name or ID
	views, err := c.viewService.ListViews(ctx)
	if err != nil {
		return nil, err
	}

	var targetView *models.View
	for _, v := range views {
		if strings.EqualFold(v.Name, stmt.From) || v.ID == stmt.From {
			targetView = v
			break
		}
	}

	if targetView == nil {
		return nil, fmt.Errorf("table or view '%s' not found", stmt.From)
	}

	// 2. Fetch live data
	viewData, err := c.viewService.GetViewData(ctx, targetView.ID)
	if err != nil {
		return nil, err
	}

	// 3. Apply optional filtering (WHERE column = value)
	filteredRows := viewData.Rows
	if stmt.WhereCol != "" && stmt.WhereVal != "" {
		filteredRows = make([]map[string]any, 0)
		for _, r := range viewData.Rows {
			val, exists := r[stmt.WhereCol]
			if exists && fmt.Sprintf("%v", val) == stmt.WhereVal {
				filteredRows = append(filteredRows, r)
			}
		}
	}

	// 4. Apply optional projection (SELECT specific columns)
	if len(stmt.Columns) > 0 && stmt.Columns[0] != "*" {
		projectedRows := make([]map[string]any, 0, len(filteredRows))
		for _, r := range filteredRows {
			proj := make(map[string]any)
			for _, col := range stmt.Columns {
				if val, ok := r[col]; ok {
					proj[col] = val
				}
			}
			projectedRows = append(projectedRows, proj)
		}
		filteredRows = projectedRows
	}

	// 5. Apply LIMIT
	if stmt.Limit > 0 && len(filteredRows) > stmt.Limit {
		filteredRows = filteredRows[:stmt.Limit]
	}

	return &SQLQueryResult{
		StatementType: string(StatementTypeSelect),
		Data: &models.ViewDataResponse{
			ViewID:    targetView.ID,
			ViewName:  targetView.Name,
			UpdatedAt: viewData.UpdatedAt,
			TotalRows: len(filteredRows),
			Rows:      filteredRows,
		},
		Message: fmt.Sprintf("Query executed successfully against view '%s' (%d rows returned)", targetView.Name, len(filteredRows)),
	}, nil
}
