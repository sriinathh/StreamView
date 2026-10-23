package materializedview

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/sriinathh/streamview/internal/models"
)

// accumulator tracks intermediate values for an aggregation row.
type accumulator struct {
	count  int64
	sum    float64
	min    float64
	max    float64
	hasVal bool
}

// rowState tracks all accumulators for a single group_by key.
type rowState struct {
	groupVal     any
	accumulators map[string]*accumulator // alias -> accumulator
}

// ViewState encapsulates in-memory state and incremental updates for a single materialized view.
type ViewState struct {
	mu   sync.RWMutex
	view *models.View
	rows map[string]*rowState // groupKeyStr -> rowState
}

// NewViewState initializes an in-memory state accumulator for a materialized view.
func NewViewState(view *models.View) *ViewState {
	return &ViewState{
		view: view,
		rows: make(map[string]*rowState),
	}
}

// ProcessEvent applies an incremental update for an event in O(1) time.
func (vs *ViewState) ProcessEvent(event *models.Event) error {
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return err
	}

	vs.mu.Lock()
	defer vs.mu.Unlock()

	// Determine group key
	groupKeyStr := "_global"
	var groupVal any = nil
	if vs.view.GroupBy != "" {
		val, exists := payload[vs.view.GroupBy]
		if !exists {
			// Skip event if group-by field is missing
			return nil
		}
		groupVal = val
		groupKeyStr = fmt.Sprintf("%v", val)
	}

	rState, exists := vs.rows[groupKeyStr]
	if !exists {
		rState = &rowState{
			groupVal:     groupVal,
			accumulators: make(map[string]*accumulator),
		}
		for _, agg := range vs.view.Aggregates {
			rState.accumulators[agg.As] = &accumulator{
				min: math.MaxFloat64,
				max: -math.MaxFloat64,
			}
		}
		vs.rows[groupKeyStr] = rState
	}

	// Update accumulators
	for _, agg := range vs.view.Aggregates {
		acc := rState.accumulators[agg.As]
		if acc == nil {
			acc = &accumulator{min: math.MaxFloat64, max: -math.MaxFloat64}
			rState.accumulators[agg.As] = acc
		}

		switch agg.Function {
		case "count":
			acc.count++
			acc.hasVal = true
		case "sum", "avg", "min", "max":
			if agg.Field == "" {
				continue
			}
			numVal, ok := extractNumeric(payload[agg.Field])
			if !ok {
				continue
			}

			acc.count++
			acc.sum += numVal
			acc.hasVal = true

			if numVal < acc.min {
				acc.min = numVal
			}
			if numVal > acc.max {
				acc.max = numVal
			}
		}
	}

	vs.view.EventsProcessed++
	vs.view.UpdatedAt = time.Now().UTC()
	return nil
}

// GetRows renders the current materialized table into an array of JSON-compatible row maps.
func (vs *ViewState) GetRows() []map[string]any {
	vs.mu.RLock()
	defer vs.mu.RUnlock()

	result := make([]map[string]any, 0, len(vs.rows))
	for _, rState := range vs.rows {
		row := make(map[string]any)

		if vs.view.GroupBy != "" {
			row[vs.view.GroupBy] = rState.groupVal
		}

		for _, agg := range vs.view.Aggregates {
			acc := rState.accumulators[agg.As]
			if acc == nil || !acc.hasVal {
				row[agg.As] = nil
				continue
			}

			switch agg.Function {
			case "count":
				row[agg.As] = acc.count
			case "sum":
				row[agg.As] = acc.sum
			case "avg":
				if acc.count > 0 {
					row[agg.As] = math.Round((acc.sum/float64(acc.count))*1000) / 1000
				} else {
					row[agg.As] = 0
				}
			case "min":
				if acc.min != math.MaxFloat64 {
					row[agg.As] = acc.min
				} else {
					row[agg.As] = nil
				}
			case "max":
				if acc.max != -math.MaxFloat64 {
					row[agg.As] = acc.max
				} else {
					row[agg.As] = nil
				}
			default:
				row[agg.As] = nil
			}
		}

		result = append(result, row)
	}

	return result
}

// GetView returns a snapshot copy of the view metadata.
func (vs *ViewState) GetView() models.View {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	return *vs.view
}

// ExportAccumulatorStates extracts a serializable snapshot of all accumulator rows.
func (vs *ViewState) ExportAccumulatorStates() []models.PersistedRowState {
	vs.mu.RLock()
	defer vs.mu.RUnlock()

	result := make([]models.PersistedRowState, 0, len(vs.rows))
	for gKey, rState := range vs.rows {
		accs := make(map[string]models.AccumulatorSnapshot, len(rState.accumulators))
		for alias, acc := range rState.accumulators {
			accs[alias] = models.AccumulatorSnapshot{
				Count:  acc.count,
				Sum:    acc.sum,
				Min:    acc.min,
				Max:    acc.max,
				HasVal: acc.hasVal,
			}
		}
		result = append(result, models.PersistedRowState{
			GroupKey:     gKey,
			GroupVal:     rState.groupVal,
			Accumulators: accs,
		})
	}
	return result
}

// RestoreAccumulatorStates rebuilds the in-memory accumulators from persisted states.
func (vs *ViewState) RestoreAccumulatorStates(states []models.PersistedRowState) {
	vs.mu.Lock()
	defer vs.mu.Unlock()

	for _, s := range states {
		rState := &rowState{
			groupVal:     s.GroupVal,
			accumulators: make(map[string]*accumulator, len(s.Accumulators)),
		}
		for alias, snap := range s.Accumulators {
			rState.accumulators[alias] = &accumulator{
				count:  snap.Count,
				sum:    snap.Sum,
				min:    snap.Min,
				max:    snap.Max,
				hasVal: snap.HasVal,
			}
		}
		vs.rows[s.GroupKey] = rState
	}
}

func extractNumeric(val any) (float64, bool) {
	if val == nil {
		return 0, false
	}
	switch v := val.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case string:
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed, true
		}
	}
	return 0, false
}
