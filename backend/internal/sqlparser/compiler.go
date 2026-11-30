package sqlparser

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
)

// SQLQueryResult encapsulates the outcome of executing a SQL statement.
type SQLQueryResult struct {
	StatementType       string                   `json:"statement_type"`
	View                *models.View             `json:"view,omitempty"`
	Data                *models.ViewDataResponse `json:"data,omitempty"`
	Message             string                   `json:"message,omitempty"`
	ExecutionPlan       string                   `json:"execution_plan,omitempty"`
	PlanCached          bool                     `json:"plan_cached,omitempty"`
	ExecutionDurationMS float64                  `json:"execution_duration_ms,omitempty"`
}

// Compiler compiles, optimizes, plans, and executes SQL queries against the StreamView engine.
type Compiler struct {
	streamRepo  repository.StreamRepository
	viewRepo    repository.ViewRepository
	viewService *services.ViewService
	planCache   *PlanCache
}

// NewCompiler initializes a SQL compiler with a bounded thread-safe plan cache.
func NewCompiler(streamRepo repository.StreamRepository, viewRepo repository.ViewRepository, viewSvc *services.ViewService) *Compiler {
	c := &Compiler{
		streamRepo:  streamRepo,
		viewRepo:    viewRepo,
		viewService: viewSvc,
		planCache:   NewPlanCache(500),
	}
	if viewSvc != nil {
		viewSvc.RegisterChangeListener(func(viewName string) {
			c.planCache.InvalidateView(viewName)
		})
	}
	return c
}

// PlanCache returns the underlying query execution plan cache.
func (c *Compiler) PlanCache() *PlanCache {
	return c.planCache
}

// SetPlanCache attaches a custom or shared query execution plan cache.
func (c *Compiler) SetPlanCache(cache *PlanCache) {
	c.planCache = cache
}

// CompilePlanWithCacheStatus constructs or retrieves an execution plan and returns whether it was cached.
func (c *Compiler) CompilePlanWithCacheStatus(ctx context.Context, sqlStr string) (ExecutionPlan, bool, error) {
	normSQL := NormalizeSQL(sqlStr)

	// 1. Fast-path: Check plan cache
	if c.planCache != nil {
		if plan, found := c.planCache.Get(normSQL); found {
			return plan, true, nil
		}
	}

	// 2. Parse SQL to AST
	parseStart := time.Now()
	parsed, err := ParseSQL(sqlStr)
	metrics.Get().ObserveSQLParse(time.Since(parseStart))
	if err != nil {
		return nil, false, fmt.Errorf("SQL parse error: %w", err)
	}

	// 3. Compile and build plan
	compileStart := time.Now()
	var plan ExecutionPlan
	switch parsed.Type {
	case StatementTypeSelect:
		plan, err = c.planSelect(ctx, parsed.Select)
		if err != nil {
			return nil, false, err
		}
	case StatementTypeCreateView:
		plan, err = c.planCreateView(ctx, parsed.CreateView)
		if err != nil {
			return nil, false, err
		}
	default:
		return nil, false, fmt.Errorf("unsupported statement type: %s", parsed.Type)
	}
	metrics.Get().ObserveSQLCompile(time.Since(compileStart))

	// 4. Cache compiled plan
	if c.planCache != nil && plan != nil {
		c.planCache.Put(normSQL, plan)
	}

	return plan, false, nil
}

// CompilePlan constructs or retrieves an execution plan for the given SQL string.
func (c *Compiler) CompilePlan(ctx context.Context, sqlStr string) (ExecutionPlan, error) {
	plan, _, err := c.CompilePlanWithCacheStatus(ctx, sqlStr)
	return plan, err
}

// CompileAndExecute parses, plans, and executes a SQL query against the engine.
func (c *Compiler) CompileAndExecute(ctx context.Context, sqlStr string) (*SQLQueryResult, error) {
	plan, cached, err := c.CompilePlanWithCacheStatus(ctx, sqlStr)
	if err != nil {
		return nil, err
	}
	execStart := time.Now()
	res, err := plan.Execute(ctx)
	if err != nil && (errors.Is(err, ErrStalePlan) || strings.Contains(err.Error(), "stale")) {
		// Plan was stale (e.g. node was disconnected and missed an invalidation notification).
		// Evict stale plan from cache and recompile fresh.
		if c.planCache != nil {
			c.planCache.InvalidateView(plan.TargetTable())
		}
		freshPlan, _, compileErr := c.CompilePlanWithCacheStatus(ctx, sqlStr)
		if compileErr != nil {
			return nil, compileErr
		}
		res, err = freshPlan.Execute(ctx)
	}
	metrics.Get().ObserveSQLExecution(time.Since(execStart))
	if err == nil && res != nil {
		res.PlanCached = cached
		if res.Data != nil {
			metrics.Get().ObserveQueryRows(len(res.Data.Rows))
		}
	}
	return res, err
}

func (c *Compiler) planSelect(ctx context.Context, stmt *SelectStmt) (ExecutionPlan, error) {
	// 1. Resolve View in O(1) time using GetViewByNameOrID
	targetView, err := c.viewService.GetViewByNameOrID(ctx, stmt.From)
	if err != nil {
		// Fallback to ListViews for case-insensitive matching if direct lookup failed
		views, lErr := c.viewService.ListViews(ctx)
		if lErr == nil {
			for _, v := range views {
				if strings.EqualFold(v.Name, stmt.From) || v.ID == stmt.From {
					targetView = v
					err = nil
					break
				}
			}
		}
	}

	if targetView == nil || err != nil {
		return nil, fmt.Errorf("table or view '%s' not found", stmt.From)
	}

	allCols := len(stmt.Columns) == 0 || (len(stmt.Columns) == 1 && stmt.Columns[0] == "*")

	return &SelectPlan{
		TargetViewID:        targetView.ID,
		TargetViewName:      targetView.Name,
		TargetViewUpdatedAt: targetView.UpdatedAt,
		Columns:             stmt.Columns,
		AllColumns:          allCols,
		WhereCol:            stmt.WhereCol,
		WhereVal:            stmt.WhereVal,
		Limit:               stmt.Limit,
		viewService:         c.viewService,
	}, nil
}

func (c *Compiler) planCreateView(ctx context.Context, stmt *CreateMaterializedViewStmt) (ExecutionPlan, error) {
	// 1. Resolve Stream by Name
	stream, err := c.streamRepo.GetByName(ctx, stmt.StreamName)
	if err != nil {
		return nil, fmt.Errorf("referenced stream '%s' not found", stmt.StreamName)
	}

	// 2. Validate field existence if stream has defined fields
	if len(stream.Fields) > 0 {
		fieldMap := make(map[string]bool, len(stream.Fields))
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

	return &CreateViewPlan{
		Stmt:        stmt,
		StreamID:    stream.ID,
		viewService: c.viewService,
	}, nil
}
