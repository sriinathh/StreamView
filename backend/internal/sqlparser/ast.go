package sqlparser

import "github.com/sriinathh/streamview/internal/models"

// StatementType identifies the parsed SQL statement type.
type StatementType string

const (
	StatementTypeCreateView StatementType = "CREATE_MATERIALIZED_VIEW"
	StatementTypeSelect     StatementType = "SELECT"
	StatementTypeDropView   StatementType = "DROP_VIEW"
)

// AggregateExpr represents an aggregate function invocation in a SELECT clause.
type AggregateExpr struct {
	Function string // "count", "sum", "avg", "min", "max"
	Field    string // target field name (empty for count(*))
	Alias    string // output column alias (e.g., AS total_revenue)
}

// CreateMaterializedViewStmt represents a parsed CREATE MATERIALIZED VIEW statement.
type CreateMaterializedViewStmt struct {
	ViewName    string
	Description string
	StreamName  string
	GroupBy     string
	Aggregates  []AggregateExpr
	Window      *models.WindowDefinition
}

// SelectStmt represents a parsed ad-hoc query against a stream or materialized view.
type SelectStmt struct {
	Columns  []string
	From     string
	WhereCol string
	WhereVal string
	Limit    int
}

// ParsedQuery wraps any parsed SQL statement.
type ParsedQuery struct {
	Type       StatementType
	CreateView *CreateMaterializedViewStmt
	Select     *SelectStmt
	RawSQL     string
}

// ToCreateViewRequest translates the AST into the engine's internal CreateViewRequest model.
func (stmt *CreateMaterializedViewStmt) ToCreateViewRequest(streamID string) models.CreateViewRequest {
	aggs := make([]models.AggregateDefinition, 0, len(stmt.Aggregates))
	for _, a := range stmt.Aggregates {
		aggs = append(aggs, models.AggregateDefinition{
			Function: a.Function,
			Field:    a.Field,
			As:       a.Alias,
		})
	}

	return models.CreateViewRequest{
		Name:        stmt.ViewName,
		Description: stmt.Description,
		StreamID:    streamID,
		GroupBy:     stmt.GroupBy,
		Aggregates:  aggs,
		Window:      stmt.Window,
	}
}
