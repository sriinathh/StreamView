package sqlparser

import (
	"testing"
	"time"
)

func TestParseCreateMaterializedView(t *testing.T) {
	sql := `
		CREATE MATERIALIZED VIEW daily_revenue
		WITH (description = 'Continuous daily revenue aggregation')
		AS SELECT
			store_id,
			COUNT(*) AS order_count,
			SUM(amount) AS total_sales,
			AVG(amount) AS avg_sale,
			MAX(amount) AS highest_sale
		FROM sales_stream
		GROUP BY store_id;
	`

	query, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("Failed to parse SQL: %v", err)
	}

	if query.Type != StatementTypeCreateView {
		t.Fatalf("Expected statement type CREATE_MATERIALIZED_VIEW, got %v", query.Type)
	}

	stmt := query.CreateView
	if stmt.ViewName != "daily_revenue" {
		t.Errorf("Expected view name 'daily_revenue', got '%s'", stmt.ViewName)
	}
	if stmt.Description != "Continuous daily revenue aggregation" {
		t.Errorf("Expected description, got '%s'", stmt.Description)
	}
	if stmt.StreamName != "sales_stream" {
		t.Errorf("Expected stream name 'sales_stream', got '%s'", stmt.StreamName)
	}
	if stmt.GroupBy != "store_id" {
		t.Errorf("Expected group by 'store_id', got '%s'", stmt.GroupBy)
	}
	if len(stmt.Aggregates) != 4 {
		t.Fatalf("Expected 4 aggregates, got %d", len(stmt.Aggregates))
	}

	agg0 := stmt.Aggregates[0]
	if agg0.Function != "count" || agg0.Alias != "order_count" {
		t.Errorf("Unexpected aggregate 0: %+v", agg0)
	}

	agg1 := stmt.Aggregates[1]
	if agg1.Function != "sum" || agg1.Field != "amount" || agg1.Alias != "total_sales" {
		t.Errorf("Unexpected aggregate 1: %+v", agg1)
	}

	agg2 := stmt.Aggregates[2]
	if agg2.Function != "avg" || agg2.Field != "amount" || agg2.Alias != "avg_sale" {
		t.Errorf("Unexpected aggregate 2: %+v", agg2)
	}

	agg3 := stmt.Aggregates[3]
	if agg3.Function != "max" || agg3.Field != "amount" || agg3.Alias != "highest_sale" {
		t.Errorf("Unexpected aggregate 3: %+v", agg3)
	}
}

func TestParseSelectStatement(t *testing.T) {
	sql := `SELECT store_id, total_sales FROM daily_revenue WHERE store_id = 'store_nyc' LIMIT 10;`

	query, err := ParseSQL(sql)
	if err != nil {
		t.Fatalf("Failed to parse SELECT SQL: %v", err)
	}

	if query.Type != StatementTypeSelect {
		t.Fatalf("Expected statement type SELECT, got %v", query.Type)
	}

	stmt := query.Select
	if stmt.From != "daily_revenue" {
		t.Errorf("Expected from 'daily_revenue', got '%s'", stmt.From)
	}
	if len(stmt.Columns) != 2 || stmt.Columns[0] != "store_id" || stmt.Columns[1] != "total_sales" {
		t.Errorf("Unexpected columns: %v", stmt.Columns)
	}
	if stmt.WhereCol != "store_id" || stmt.WhereVal != "store_nyc" {
		t.Errorf("Unexpected WHERE: col=%s, val=%s", stmt.WhereCol, stmt.WhereVal)
	}
	if stmt.Limit != 10 {
		t.Errorf("Expected limit 10, got %d", stmt.Limit)
	}
}

func TestParseWindowedMaterializedView(t *testing.T) {
	// 1. Tumbling window query
	sqlTumbling := `
		CREATE MATERIALIZED VIEW hourly_sales AS 
		SELECT region, COUNT(*) AS order_count, SUM(amount) AS total_amount 
		FROM orders 
		GROUP BY region 
		TUMBLING WINDOW 1 MINUTE;
	`

	query, err := ParseSQL(sqlTumbling)
	if err != nil {
		t.Fatalf("Failed to parse tumbling window SQL: %v", err)
	}

	if query.Type != StatementTypeCreateView {
		t.Fatalf("Expected CREATE_MATERIALIZED_VIEW, got %v", query.Type)
	}

	stmt := query.CreateView
	if stmt.Window == nil {
		t.Fatalf("Expected window definition to be parsed, got nil")
	}
	if stmt.Window.Type != "tumbling" {
		t.Errorf("Expected window type 'tumbling', got '%s'", stmt.Window.Type)
	}
	if stmt.Window.Duration != time.Minute {
		t.Errorf("Expected duration 1m, got %v", stmt.Window.Duration)
	}

	req := stmt.ToCreateViewRequest("orders")
	if req.Window == nil || req.Window.Type != "tumbling" || req.Window.Duration != time.Minute {
		t.Errorf("ToCreateViewRequest did not map Window correctly: %+v", req.Window)
	}

	// 2. Sliding window query
	sqlSliding := `
		CREATE MATERIALIZED VIEW rolling_sales AS 
		SELECT region, AVG(amount) AS avg_amount 
		FROM orders 
		GROUP BY region 
		SLIDING WINDOW 5 MINUTES SLIDE 1 MINUTE;
	`

	querySlide, err := ParseSQL(sqlSliding)
	if err != nil {
		t.Fatalf("Failed to parse sliding window SQL: %v", err)
	}
	stmtSlide := querySlide.CreateView
	if stmtSlide.Window == nil {
		t.Fatalf("Expected window definition for sliding, got nil")
	}
	if stmtSlide.Window.Type != "sliding" {
		t.Errorf("Expected sliding window type, got '%s'", stmtSlide.Window.Type)
	}
	if stmtSlide.Window.Duration != 5*time.Minute {
		t.Errorf("Expected duration 5m, got %v", stmtSlide.Window.Duration)
	}
	if stmtSlide.Window.Slide != time.Minute {
		t.Errorf("Expected slide 1m, got %v", stmtSlide.Window.Slide)
	}

	// 3. Error case: sliding window without slide interval
	sqlInvalid := `
		CREATE MATERIALIZED VIEW bad_window AS 
		SELECT region, COUNT(*) AS c 
		FROM orders 
		GROUP BY region 
		SLIDING WINDOW 5 MINUTES;
	`
	_, errInvalid := ParseSQL(sqlInvalid)
	if errInvalid == nil {
		t.Errorf("Expected error when SLIDING WINDOW lacks SLIDE keyword, got nil")
	}
}

