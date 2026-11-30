package sqlparser

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/services"
)

// ErrStalePlan indicates that a cached plan refers to an outdated or non-existent view generation.
var ErrStalePlan = errors.New("cached execution plan is stale")

// ExecutionPlan represents a pre-compiled, validated execution strategy for a SQL query.
type ExecutionPlan interface {
	Execute(ctx context.Context) (*SQLQueryResult, error)
	StatementType() StatementType
	TargetTable() string
	Explain() string
}

// SelectPlan executes pre-validated SELECT queries with fast filtering and projection.
type SelectPlan struct {
	TargetViewID        string
	TargetViewName      string
	TargetViewUpdatedAt time.Time
	Columns             []string
	AllColumns          bool
	WhereCol            string
	WhereVal            string
	Limit               int
	viewService         *services.ViewService
}

func (p *SelectPlan) StatementType() StatementType {
	return StatementTypeSelect
}

func (p *SelectPlan) TargetTable() string {
	return p.TargetViewName
}

func (p *SelectPlan) Explain() string {
	filterDesc := "AllRows"
	if p.WhereCol != "" {
		filterDesc = fmt.Sprintf("PushdownFilter(%s=%s)", p.WhereCol, p.WhereVal)
	}
	projDesc := "AllColumns"
	if !p.AllColumns && len(p.Columns) > 0 {
		projDesc = fmt.Sprintf("Projection([%s])", strings.Join(p.Columns, ", "))
	}
	limitDesc := "Unbounded"
	if p.Limit > 0 {
		limitDesc = fmt.Sprintf("Limit(%d)", p.Limit)
	}
	return fmt.Sprintf("SelectPlan: ScanView('%s') -> %s -> %s -> %s", p.TargetViewName, filterDesc, projDesc, limitDesc)
}

func (p *SelectPlan) Execute(ctx context.Context) (*SQLQueryResult, error) {
	// Guard against stale plan if view was deleted, altered, or recreated while this node was disconnected
	currentView, err := p.viewService.GetViewByNameOrID(ctx, p.TargetViewName)
	if err != nil {
		return nil, fmt.Errorf("%w: view '%s' no longer exists", ErrStalePlan, p.TargetViewName)
	}
	if currentView.ID != p.TargetViewID || (!p.TargetViewUpdatedAt.IsZero() && !currentView.UpdatedAt.Equal(p.TargetViewUpdatedAt)) {
		return nil, fmt.Errorf("%w: view '%s' schema or generation changed", ErrStalePlan, p.TargetViewName)
	}

	// Execute with pushdown filtering, column projection, and limit
	viewData, err := p.viewService.GetFilteredViewData(ctx, p.TargetViewID, p.WhereCol, p.WhereVal, p.Columns, p.Limit)
	if err != nil {
		return nil, err
	}

	return &SQLQueryResult{
		StatementType: string(StatementTypeSelect),
		Data:          viewData,
		Message:       fmt.Sprintf("Query executed successfully against view '%s' (%d rows returned)", p.TargetViewName, len(viewData.Rows)),
		ExecutionPlan: p.Explain(),
	}, nil
}

// CreateViewPlan executes validated CREATE MATERIALIZED VIEW statements.
type CreateViewPlan struct {
	Stmt        *CreateMaterializedViewStmt
	StreamID    string
	viewService *services.ViewService
}

func (p *CreateViewPlan) StatementType() StatementType {
	return StatementTypeCreateView
}

func (p *CreateViewPlan) TargetTable() string {
	return p.Stmt.ViewName
}

func (p *CreateViewPlan) Explain() string {
	return fmt.Sprintf("CreateViewPlan: CreateMaterializedView('%s' on stream '%s')", p.Stmt.ViewName, p.Stmt.StreamName)
}

func (p *CreateViewPlan) Execute(ctx context.Context) (*SQLQueryResult, error) {
	req := p.Stmt.ToCreateViewRequest(p.StreamID)
	view, err := p.viewService.CreateView(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create materialized view: %w", err)
	}

	return &SQLQueryResult{
		StatementType: string(StatementTypeCreateView),
		View:          view,
		Message:       fmt.Sprintf("Materialized view '%s' created successfully on stream '%s'", view.Name, p.Stmt.StreamName),
		ExecutionPlan: p.Explain(),
	}, nil
}

type cachedPlanEntry struct {
	plan      ExecutionPlan
	createdAt time.Time
}

// PlanCache provides bounded, thread-safe LRU caching of compiled execution plans with TTL.
type PlanCache struct {
	mu       sync.RWMutex
	capacity int
	ttl      time.Duration
	plans    map[string]cachedPlanEntry
	order    []string // simple FIFO/LRU tracking
	hits     uint64
	misses   uint64
}

// NewPlanCache creates a bounded query plan cache with a default 60-second TTL.
func NewPlanCache(capacity int) *PlanCache {
	if capacity <= 0 {
		capacity = 500
	}
	return &PlanCache{
		capacity: capacity,
		ttl:      60 * time.Second,
		plans:    make(map[string]cachedPlanEntry, capacity),
		order:    make([]string, 0, capacity),
	}
}

// SetTTL adjusts the cache TTL.
func (c *PlanCache) SetTTL(d time.Duration) {
	if c != nil {
		c.mu.Lock()
		c.ttl = d
		c.mu.Unlock()
	}
}

// Get retrieves a cached execution plan for a normalized SQL string.
func (c *PlanCache) Get(normalizedSQL string) (ExecutionPlan, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	entry, found := c.plans[normalizedSQL]
	c.mu.RUnlock()

	if found {
		// Evict if expired
		if c.ttl > 0 && time.Since(entry.createdAt) > c.ttl {
			c.mu.Lock()
			delete(c.plans, normalizedSQL)
			c.mu.Unlock()
			atomic.AddUint64(&c.misses, 1)
			metrics.Get().ObservePlanCache(false)
			return nil, false
		}

		atomic.AddUint64(&c.hits, 1)
		metrics.Get().ObservePlanCache(true)
		return entry.plan, true
	}

	atomic.AddUint64(&c.misses, 1)
	metrics.Get().ObservePlanCache(false)
	return nil, false
}

// Put caches an execution plan under bounded capacity.
func (c *PlanCache) Put(normalizedSQL string, plan ExecutionPlan) {
	if c == nil || plan == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	entry := cachedPlanEntry{
		plan:      plan,
		createdAt: time.Now(),
	}

	if _, exists := c.plans[normalizedSQL]; exists {
		c.plans[normalizedSQL] = entry
		return
	}

	// Evict oldest if capacity exceeded
	if len(c.plans) >= c.capacity && len(c.order) > 0 {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.plans, oldest)
	}

	c.plans[normalizedSQL] = entry
	c.order = append(c.order, normalizedSQL)
}

// InvalidateView removes all plans referencing a specific view name.
func (c *PlanCache) InvalidateView(viewName string) {
	if c == nil || viewName == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	var newOrder []string
	for _, key := range c.order {
		entry, ok := c.plans[key]
		if ok && strings.EqualFold(entry.plan.TargetTable(), viewName) {
			delete(c.plans, key)
		} else {
			newOrder = append(newOrder, key)
		}
	}
	c.order = newOrder
}

// InvalidateAll clears all cached execution plans.
func (c *PlanCache) InvalidateAll() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	c.plans = make(map[string]cachedPlanEntry, c.capacity)
	c.order = c.order[:0]
}

// Stats returns hit count, miss count, and current cached plan count.
func (c *PlanCache) Stats() (hits, misses uint64, size int) {
	if c == nil {
		return 0, 0, 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return atomic.LoadUint64(&c.hits), atomic.LoadUint64(&c.misses), len(c.plans)
}

// NormalizeSQL produces a deterministic, whitespace-normalized query fingerprint.
func NormalizeSQL(sqlStr string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(sqlStr)), " ")
}

// matchValue performs allocation-free equality checks across standard numeric and string types.
func matchValue(val any, target string) bool {
	switch v := val.(type) {
	case string:
		return v == target
	case float64:
		if f, err := strconv.ParseFloat(target, 64); err == nil {
			return v == f
		}
		return strconv.FormatFloat(v, 'f', -1, 64) == target
	case int64:
		if i, err := strconv.ParseInt(target, 10, 64); err == nil {
			return v == i
		}
		return strconv.FormatInt(v, 10) == target
	case int:
		if i, err := strconv.Atoi(target); err == nil {
			return v == i
		}
		return strconv.Itoa(v) == target
	case bool:
		if b, err := strconv.ParseBool(target); err == nil {
			return v == b
		}
		return strconv.FormatBool(v) == target
	default:
		return fmt.Sprintf("%v", v) == target
	}
}
