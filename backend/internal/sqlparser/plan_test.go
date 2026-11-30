package sqlparser_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sriinathh/streamview/internal/engine"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/sqlparser"
)

func setupTestCompiler(t *testing.T) (*sqlparser.Compiler, *models.View, func()) {
	ctx := context.Background()
	streamRepo := repository.NewInMemoryStreamRepository()
	_ = streamRepo.Create(ctx, &models.Stream{
		ID:   "stream_users",
		Name: "users",
		Fields: []models.StreamField{
			{Name: "country", Type: "string"},
			{Name: "score", Type: "float"},
		},
	})

	eng := engine.NewEngine()
	view := &models.View{
		ID:       "view_users_active",
		Name:     "user_scores",
		StreamID: "stream_users",
		GroupBy:  "country",
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_users"},
			{Function: "sum", Field: "score", As: "total_score"},
			{Function: "avg", Field: "score", As: "avg_score"},
			{Function: "min", Field: "score", As: "min_score"},
			{Function: "max", Field: "score", As: "max_score"},
		},
		Status: "active",
	}

	state, err := eng.RegisterView(ctx, view, nil)
	require.NoError(t, err)

	// Seed 3 groups
	_ = state.ProcessEvent(&models.Event{
		ID:       "evt_1",
		StreamID: "stream_users",
		Payload:  []byte(`{"country":"US","score":100.0}`),
	})
	_ = state.ProcessEvent(&models.Event{
		ID:       "evt_2",
		StreamID: "stream_users",
		Payload:  []byte(`{"country":"US","score":200.0}`),
	})
	_ = state.ProcessEvent(&models.Event{
		ID:       "evt_3",
		StreamID: "stream_users",
		Payload:  []byte(`{"country":"CA","score":150.0}`),
	})

	viewSvc := services.NewViewService(eng, streamRepo, nil)
	compiler := sqlparser.NewCompiler(streamRepo, nil, viewSvc)

	return compiler, view, func() {}
}

func TestPlanCache_HitAndMiss(t *testing.T) {
	compiler, _, cleanup := setupTestCompiler(t)
	defer cleanup()
	ctx := context.Background()

	cache := compiler.PlanCache()
	require.NotNil(t, cache)

	query := "SELECT country, total_score FROM user_scores WHERE country = 'US'"

	// First execution: Miss + Cache populate
	plan1, err := compiler.CompilePlan(ctx, query)
	require.NoError(t, err)
	require.NotNil(t, plan1)

	hits, misses, size := cache.Stats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, 1, size)

	// Second execution: Cache hit
	plan2, err := compiler.CompilePlan(ctx, query)
	require.NoError(t, err)
	assert.Same(t, plan1, plan2, "Subsequent compilation must reuse cached execution plan")

	hits, misses, size = cache.Stats()
	assert.Equal(t, uint64(1), hits)
	assert.Equal(t, uint64(1), misses)
	assert.Equal(t, 1, size)

	// Execution of plan produces correct results
	res, err := plan2.Execute(ctx)
	require.NoError(t, err)
	require.NotNil(t, res.Data)
	assert.Equal(t, 1, res.Data.TotalRows)
	assert.Equal(t, "US", res.Data.Rows[0]["country"])
	assert.Equal(t, 300.0, res.Data.Rows[0]["total_score"])
}

func TestPlanCache_EquivalentQueries(t *testing.T) {
	compiler, _, cleanup := setupTestCompiler(t)
	defer cleanup()
	ctx := context.Background()

	cache := compiler.PlanCache()

	// Whitespace variations of the same query should hit the same normalized plan
	q1 := "SELECT country, total_score FROM user_scores WHERE country = 'US'"
	q2 := "  SELECT   country,  total_score   FROM   user_scores   WHERE country = 'US'  "

	p1, err := compiler.CompilePlan(ctx, q1)
	require.NoError(t, err)

	p2, err := compiler.CompilePlan(ctx, q2)
	require.NoError(t, err)

	assert.Same(t, p1, p2, "Equivalent whitespace-variant queries must share the same plan")
	hits, _, _ := cache.Stats()
	assert.Equal(t, uint64(1), hits)
}

func TestPlanCache_Invalidation(t *testing.T) {
	compiler, view, cleanup := setupTestCompiler(t)
	defer cleanup()
	ctx := context.Background()

	cache := compiler.PlanCache()
	query := "SELECT * FROM user_scores"

	_, err := compiler.CompilePlan(ctx, query)
	require.NoError(t, err)
	_, _, size := cache.Stats()
	assert.Equal(t, 1, size)

	// Invalidate specific view
	cache.InvalidateView(view.Name)
	_, _, size = cache.Stats()
	assert.Equal(t, 0, size, "Cache should be empty after view invalidation")

	// Compile again: must be a cache miss
	_, err = compiler.CompilePlan(ctx, query)
	require.NoError(t, err)
	hits, misses, _ := cache.Stats()
	assert.Equal(t, uint64(0), hits)
	assert.Equal(t, uint64(2), misses)

	// InvalidateAll
	cache.InvalidateAll()
	_, _, size = cache.Stats()
	assert.Equal(t, 0, size)
}

func TestPlanCache_CapacityBoundLRU(t *testing.T) {
	cache := sqlparser.NewPlanCache(3) // Cap at 3 plans

	for i := 0; i < 5; i++ {
		plan := &sqlparser.SelectPlan{
			TargetViewID:   fmt.Sprintf("view_%d", i),
			TargetViewName: fmt.Sprintf("view_%d", i),
		}
		cache.Put(fmt.Sprintf("SELECT * FROM view_%d", i), plan)
	}

	_, _, size := cache.Stats()
	assert.Equal(t, 3, size, "Plan cache must never exceed capacity")

	// view_0 and view_1 should have been evicted
	_, found0 := cache.Get("SELECT * FROM view_0")
	assert.False(t, found0)
	_, found4 := cache.Get("SELECT * FROM view_4")
	assert.True(t, found4)
}

func TestPlanCache_ConcurrentAccess(t *testing.T) {
	compiler, _, cleanup := setupTestCompiler(t)
	defer cleanup()

	const numGoroutines = 16
	const numQueries = 50

	var wg sync.WaitGroup
	errCh := make(chan error, numGoroutines*numQueries)

	for g := 0; g < numGoroutines; g++ {
		wg.Add(1)
		go func(gID int) {
			defer wg.Done()
			ctx := context.Background()
			for q := 0; q < numQueries; q++ {
				query := fmt.Sprintf("SELECT country, total_score FROM user_scores WHERE country = '%s'", "US")
				res, err := compiler.CompileAndExecute(ctx, query)
				if err != nil {
					errCh <- err
					return
				}
				if res == nil || res.Data == nil || res.Data.TotalRows == 0 {
					errCh <- fmt.Errorf("unexpected empty result")
					return
				}
			}
		}(g)
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		require.NoError(t, err)
	}
}

func TestPlanCache_UnknownViewOrField(t *testing.T) {
	compiler, _, cleanup := setupTestCompiler(t)
	defer cleanup()
	ctx := context.Background()

	// Unknown view
	_, err := compiler.CompilePlan(ctx, "SELECT * FROM nonexistent_table")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "table or view 'nonexistent_table' not found")

	// Invalid SQL syntax
	_, err = compiler.CompilePlan(ctx, "MALFORMED SQL !!!")
	assert.Error(t, err)
}

func TestPlan_ExplainAndCacheStatus(t *testing.T) {
	compiler, _, cleanup := setupTestCompiler(t)
	defer cleanup()
	ctx := context.Background()

	query := "SELECT country, total_score FROM user_scores WHERE country = 'US' LIMIT 5"

	// First execution: cached = false
	plan, cached, err := compiler.CompilePlanWithCacheStatus(ctx, query)
	require.NoError(t, err)
	assert.False(t, cached)
	assert.Contains(t, plan.Explain(), "ScanView('user_scores')")
	assert.Contains(t, plan.Explain(), "PushdownFilter(country=US)")
	assert.Contains(t, plan.Explain(), "Projection([country, total_score])")
	assert.Contains(t, plan.Explain(), "Limit(5)")

	// Execute
	res, err := plan.Execute(ctx)
	require.NoError(t, err)
	assert.Contains(t, res.ExecutionPlan, "ScanView('user_scores')")

	// Second execution: cached = true
	_, cached2, err := compiler.CompilePlanWithCacheStatus(ctx, query)
	require.NoError(t, err)
	assert.True(t, cached2)
}

func TestPlanCache_DisconnectedNode_StalePlanRecovery(t *testing.T) {
	ctx := context.Background()
	streamRepo := repository.NewInMemoryStreamRepository()
	_ = streamRepo.Create(ctx, &models.Stream{
		ID:   "stream_users",
		Name: "users",
		Fields: []models.StreamField{
			{Name: "country", Type: "string"},
			{Name: "score", Type: "float"},
		},
	})

	eng := engine.NewEngine()
	view1 := &models.View{
		ID:        "view_v1",
		Name:      "user_scores",
		StreamID:  "stream_users",
		GroupBy:   "country",
		UpdatedAt: time.Now().UTC().Add(-10 * time.Minute),
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_users"},
			{Function: "sum", Field: "score", As: "total_score"},
		},
		Status: "active",
	}

	state1, err := eng.RegisterView(ctx, view1, nil)
	require.NoError(t, err)
	_ = state1.ProcessEvent(&models.Event{
		ID:       "evt_1",
		StreamID: "stream_users",
		Payload:  []byte(`{"country":"US","score":100.0}`),
	})

	viewSvc := services.NewViewService(eng, streamRepo, nil)
	compiler := sqlparser.NewCompiler(streamRepo, nil, viewSvc)

	query := "SELECT country, total_score FROM user_scores WHERE country = 'US'"

	// Step 1: Initial compilation caches plan pointing to view_v1
	res1, err := compiler.CompileAndExecute(ctx, query)
	require.NoError(t, err)
	require.NotNil(t, res1.Data)
	assert.Equal(t, 100.0, res1.Data.Rows[0]["total_score"])

	// Step 2: Simulate disconnected node missing invalidation.
	// Peer node drops view_v1 and creates view_v2 with updated data.
	_ = eng.DeleteView("view_v1")
	view2 := &models.View{
		ID:        "view_v2",
		Name:      "user_scores",
		StreamID:  "stream_users",
		GroupBy:   "country",
		UpdatedAt: time.Now().UTC(),
		Aggregates: []models.AggregateDefinition{
			{Function: "count", As: "total_users"},
			{Function: "sum", Field: "score", As: "total_score"},
		},
		Status: "active",
	}
	state2, err := eng.RegisterView(ctx, view2, nil)
	require.NoError(t, err)
	_ = state2.ProcessEvent(&models.Event{
		ID:       "evt_2",
		StreamID: "stream_users",
		Payload:  []byte(`{"country":"US","score":999.0}`),
	})

	// Step 3: Disconnected node still holds cached plan for view_v1.
	// Execution MUST detect stale plan, evict it, recompile against view_v2, and return 999.0!
	res2, err := compiler.CompileAndExecute(ctx, query)
	require.NoError(t, err, "CompileAndExecute must transparently recover from stale plan")
	require.NotNil(t, res2.Data)
	assert.Equal(t, 1, res2.Data.TotalRows)
	assert.Equal(t, 999.0, res2.Data.Rows[0]["total_score"], "Must reflect updated view_v2 state")
}

func TestPlanCache_TTL_Expiration(t *testing.T) {
	cache := sqlparser.NewPlanCache(10)
	cache.SetTTL(50 * time.Millisecond) // Short TTL for test

	plan := &sqlparser.SelectPlan{
		TargetViewID:   "v_ttl",
		TargetViewName: "v_ttl",
	}
	cache.Put("SELECT * FROM v_ttl", plan)

	// Immediate lookup succeeds
	p1, found1 := cache.Get("SELECT * FROM v_ttl")
	assert.True(t, found1)
	assert.NotNil(t, p1)

	// Wait for TTL expiration
	time.Sleep(65 * time.Millisecond)

	// Lookup after TTL should return miss and evict
	p2, found2 := cache.Get("SELECT * FROM v_ttl")
	assert.False(t, found2, "Expired plan must return cache miss")
	assert.Nil(t, p2)
}

func TestQueryCorrectness_OperatorsAndTypes(t *testing.T) {
	compiler, _, cleanup := setupTestCompiler(t)
	defer cleanup()
	ctx := context.Background()

	// 1. Point lookup on group key (US: total 300, CA: 150)
	res, err := compiler.CompileAndExecute(ctx, "SELECT country, total_score FROM user_scores WHERE country = 'US'")
	require.NoError(t, err)
	assert.Equal(t, 1, res.Data.TotalRows)
	assert.Equal(t, "US", res.Data.Rows[0]["country"])
	assert.Equal(t, 300.0, res.Data.Rows[0]["total_score"])

	// 2. Case-insensitive group-by column matching
	res, err = compiler.CompileAndExecute(ctx, "SELECT country FROM user_scores WHERE COUNTRY = 'ca'")
	require.NoError(t, err)
	assert.Equal(t, 1, res.Data.TotalRows)
	assert.Equal(t, "CA", res.Data.Rows[0]["country"])

	// 3. Aggregate COUNT matching
	res, err = compiler.CompileAndExecute(ctx, "SELECT country, total_users FROM user_scores WHERE total_users = 2")
	require.NoError(t, err)
	assert.Equal(t, 1, res.Data.TotalRows)
	assert.Equal(t, "US", res.Data.Rows[0]["country"])

	// 4. Aggregate SUM matching with float literal
	res, err = compiler.CompileAndExecute(ctx, "SELECT country, total_score FROM user_scores WHERE total_score = 300.0")
	require.NoError(t, err)
	assert.Equal(t, 1, res.Data.TotalRows)
	assert.Equal(t, "US", res.Data.Rows[0]["country"])

	// 5. Aggregate AVG matching
	res, err = compiler.CompileAndExecute(ctx, "SELECT country, avg_score FROM user_scores WHERE avg_score = 150")
	require.NoError(t, err)
	// US has sum 300, count 2 -> avg 150. CA has sum 150, count 1 -> avg 150. Both match!
	assert.Equal(t, 2, res.Data.TotalRows)

	// 6. Aggregate MIN and MAX matching
	res, err = compiler.CompileAndExecute(ctx, "SELECT country, min_score, max_score FROM user_scores WHERE min_score = 100")
	require.NoError(t, err)
	assert.Equal(t, 1, res.Data.TotalRows)
	assert.Equal(t, "US", res.Data.Rows[0]["country"])
	assert.Equal(t, 100.0, res.Data.Rows[0]["min_score"])
	assert.Equal(t, 200.0, res.Data.Rows[0]["max_score"])

	// 7. Column projection (only requested columns present)
	res, err = compiler.CompileAndExecute(ctx, "SELECT total_score, country FROM user_scores WHERE country = 'CA'")
	require.NoError(t, err)
	assert.Equal(t, 1, res.Data.TotalRows)
	row := res.Data.Rows[0]
	assert.Equal(t, "CA", row["country"])
	assert.Equal(t, 150.0, row["total_score"])
	_, hasAvg := row["avg_score"]
	assert.False(t, hasAvg, "Projected row must not contain unrequested columns")
	_, hasUsers := row["total_users"]
	assert.False(t, hasUsers, "Projected row must not contain unrequested columns")

	// 8. LIMIT handling
	res, err = compiler.CompileAndExecute(ctx, "SELECT * FROM user_scores LIMIT 1")
	require.NoError(t, err)
	assert.Equal(t, 1, res.Data.TotalRows)

	// 9. Empty results handling (must return 0 rows gracefully, not error or panic)
	res, err = compiler.CompileAndExecute(ctx, "SELECT * FROM user_scores WHERE country = 'NONEXISTENT'")
	require.NoError(t, err)
	require.NotNil(t, res.Data)
	assert.Equal(t, 0, res.Data.TotalRows)
	assert.Empty(t, res.Data.Rows)
}


