package materializedview

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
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
// It supports both lifetime aggregates (vs.rows) and time-windowed aggregates (vs.windowRows).
type ViewState struct {
	mu         sync.RWMutex
	processMu  sync.Mutex
	view       *models.View
	rows       map[string]*rowState             // lifetime views: groupKeyStr -> rowState
	windowRows map[string]map[string]*rowState // windowed views: windowKey -> groupKeyStr -> rowState
	windows    map[string]models.Window         // windowKey -> Window definition [Start, End)
	watermark  time.Time                        // current stream event-time watermark
}

// NewViewState initializes an in-memory state accumulator for a materialized view.
func NewViewState(view *models.View) *ViewState {
	return &ViewState{
		view:       view,
		rows:       make(map[string]*rowState),
		windowRows: make(map[string]map[string]*rowState),
		windows:    make(map[string]models.Window),
	}
}

// SetWatermark updates the event-time watermark observed by this view.
func (vs *ViewState) SetWatermark(wm time.Time) {
	vs.mu.Lock()
	defer vs.mu.Unlock()
	if wm.After(vs.watermark) {
		vs.watermark = wm
	}
}

// GetWatermark retrieves the current event-time watermark observed by this view.
func (vs *ViewState) GetWatermark() time.Time {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	return vs.watermark
}

// ProcessEvent applies an incremental update for an event in O(1) time.
func (vs *ViewState) ProcessEvent(event *models.Event) error {
	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return err
	}
	if nested, ok := payload["payload"].(map[string]any); ok {
		for k, v := range nested {
			if _, exists := payload[k]; !exists {
				payload[k] = v
			}
		}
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

	if vs.view.Window == nil {
		// Lifetime view update
		rState, exists := vs.rows[groupKeyStr]
		if !exists {
			rState = newRowState(groupVal, vs.view.Aggregates)
			vs.rows[groupKeyStr] = rState
		}
		updateRowState(rState, vs.view.Aggregates, payload)
	} else {
		// Time-windowed view update: assign to applicable window(s)
		applicableWindows, err := vs.view.Window.AssignWindows(event.EventTime)
		if err != nil {
			return err
		}

		for _, w := range applicableWindows {
			// Check if window is finalized relative to watermark
			if !vs.watermark.IsZero() {
				allowedLateness := time.Duration(0)
				latePolicy := "drop"
				if vs.view.Window != nil {
					allowedLateness = vs.view.Window.AllowedLateness
					if vs.view.Window.LateEventPolicy != "" {
						latePolicy = vs.view.Window.LateEventPolicy
					}
				}

				finalizedThreshold := w.End.Add(allowedLateness)
				if !vs.watermark.Before(finalizedThreshold) {
					if latePolicy == "drop" || latePolicy == "dead_letter" {
						continue
					}
				}
			}

			wKey := w.Key()
			gMap, exists := vs.windowRows[wKey]
			if !exists {
				gMap = make(map[string]*rowState)
				vs.windowRows[wKey] = gMap
				vs.windows[wKey] = w
			}

			rState, exists := gMap[groupKeyStr]
			if !exists {
				rState = newRowState(groupVal, vs.view.Aggregates)
				gMap[groupKeyStr] = rState
			}
			updateRowState(rState, vs.view.Aggregates, payload)
		}
	}

	vs.view.EventsProcessed++
	vs.view.UpdatedAt = time.Now().UTC()
	return nil
}

// PreviewProcessEvent calculates the proposed aggregate updates without mutating in-memory state.
// It acquires processMu to serialize concurrent updates for this view and returns the updated
// PersistedRowState slice, projected events_processed, a commitFunc (to apply on DB commit), and
// a rollbackFunc (to release processMu on DB abort).
func (vs *ViewState) PreviewProcessEvent(event *models.Event) ([]models.PersistedRowState, int64, func(), func(), error) {
	vs.processMu.Lock()

	var payload map[string]any
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		vs.processMu.Unlock()
		return nil, 0, nil, nil, err
	}
	if nested, ok := payload["payload"].(map[string]any); ok {
		for k, v := range nested {
			if _, exists := payload[k]; !exists {
				payload[k] = v
			}
		}
	}

	vs.mu.RLock()
	// Determine group key
	groupKeyStr := "_global"
	var groupVal any = nil
	if vs.view.GroupBy != "" {
		val, exists := payload[vs.view.GroupBy]
		if !exists {
			// Skip event if group-by field is missing
			vs.mu.RUnlock()
			return nil, vs.view.EventsProcessed, func() { vs.processMu.Unlock() }, func() { vs.processMu.Unlock() }, nil
		}
		groupVal = val
		groupKeyStr = fmt.Sprintf("%v", val)
	}

	if vs.view.Window == nil {
		// Non-windowed lifetime view preview
		rState := vs.rows[groupKeyStr]
		newRow := cloneOrInitRowState(rState, groupVal, vs.view.Aggregates)
		vs.mu.RUnlock()

		updateRowState(newRow, vs.view.Aggregates, payload)
		persisted := snapshotRowStateWithDelta(groupKeyStr, groupVal, nil, nil, "", rState, newRow, payload, vs.view.Aggregates)
		newEventsProcessed := vs.view.EventsProcessed + 1

		var once sync.Once
		commitFunc := func() {
			once.Do(func() {
				vs.mu.Lock()
				vs.rows[groupKeyStr] = newRow
				vs.view.EventsProcessed = newEventsProcessed
				vs.view.UpdatedAt = time.Now().UTC()
				vs.mu.Unlock()
				vs.processMu.Unlock()
			})
		}
		rollbackFunc := func() {
			once.Do(func() {
				vs.processMu.Unlock()
			})
		}

		return []models.PersistedRowState{persisted}, newEventsProcessed, commitFunc, rollbackFunc, nil
	}

	// Windowed view preview
	applicableWindows, err := vs.view.Window.AssignWindows(event.EventTime)
	if err != nil {
		vs.mu.RUnlock()
		vs.processMu.Unlock()
		return nil, 0, nil, nil, err
	}

	type windowUpdate struct {
		window   models.Window
		wKey     string
		newRow   *rowState
		snapRow  models.PersistedRowState
	}

	updates := make([]windowUpdate, 0, len(applicableWindows))
	persistedList := make([]models.PersistedRowState, 0, len(applicableWindows))

	for _, w := range applicableWindows {
		// Watermark finalization and allowed lateness evaluation
		if !vs.watermark.IsZero() {
			allowedLateness := time.Duration(0)
			latePolicy := "drop"
			if vs.view.Window != nil {
				allowedLateness = vs.view.Window.AllowedLateness
				if vs.view.Window.LateEventPolicy != "" {
					latePolicy = vs.view.Window.LateEventPolicy
				}
			}

			finalizedThreshold := w.End.Add(allowedLateness)
			if !vs.watermark.Before(finalizedThreshold) {
				if latePolicy == "drop" || latePolicy == "dead_letter" {
					continue
				}
			}
		}

		wKey := w.Key()
		var existingRow *rowState
		if gMap, ok := vs.windowRows[wKey]; ok {
			existingRow = gMap[groupKeyStr]
		}
		newRow := cloneOrInitRowState(existingRow, groupVal, vs.view.Aggregates)
		updateRowState(newRow, vs.view.Aggregates, payload)

		wStart := w.Start
		wEnd := w.End
		snap := snapshotRowStateWithDelta(groupKeyStr, groupVal, &wStart, &wEnd, wKey, existingRow, newRow, payload, vs.view.Aggregates)

		updates = append(updates, windowUpdate{
			window:  w,
			wKey:    wKey,
			newRow:  newRow,
			snapRow: snap,
		})
		persistedList = append(persistedList, snap)
	}
	vs.mu.RUnlock()

	if len(updates) == 0 {
		vs.processMu.Unlock()
		return nil, vs.view.EventsProcessed, func() {}, func() {}, nil
	}

	newEventsProcessed := vs.view.EventsProcessed + 1

	var once sync.Once
	commitFunc := func() {
		once.Do(func() {
			vs.mu.Lock()
			for _, u := range updates {
				gMap, ok := vs.windowRows[u.wKey]
				if !ok {
					gMap = make(map[string]*rowState)
					vs.windowRows[u.wKey] = gMap
					vs.windows[u.wKey] = u.window
				}
				gMap[groupKeyStr] = u.newRow
			}
			vs.view.EventsProcessed = newEventsProcessed
			vs.view.UpdatedAt = time.Now().UTC()
			vs.mu.Unlock()
			vs.processMu.Unlock()
		})
	}

	rollbackFunc := func() {
		once.Do(func() {
			vs.processMu.Unlock()
		})
	}

	return persistedList, newEventsProcessed, commitFunc, rollbackFunc, nil
}

// GetRows renders the current materialized table into an array of JSON-compatible row maps.
// For windowed views, rows include window_start, window_end, and window_key, sorted deterministically.
func (vs *ViewState) GetRows() []map[string]any {
	vs.mu.RLock()
	defer vs.mu.RUnlock()

	if vs.view.Window == nil {
		// Lifetime view rows
		result := make([]map[string]any, 0, len(vs.rows))
		for _, rState := range vs.rows {
			row := renderRow(vs.view.GroupBy, rState, vs.view.Aggregates)
			result = append(result, row)
		}
		return result
	}

	// Windowed view rows sorted chronologically by window start, then group key
	type sortableWindow struct {
		key    string
		window models.Window
	}
	sortedWindows := make([]sortableWindow, 0, len(vs.windows))
	for k, w := range vs.windows {
		sortedWindows = append(sortedWindows, sortableWindow{key: k, window: w})
	}
	sort.Slice(sortedWindows, func(i, j int) bool {
		if sortedWindows[i].window.Start.Equal(sortedWindows[j].window.Start) {
			return sortedWindows[i].window.End.Before(sortedWindows[j].window.End)
		}
		return sortedWindows[i].window.Start.Before(sortedWindows[j].window.Start)
	})

	var result []map[string]any
	for _, sw := range sortedWindows {
		gMap := vs.windowRows[sw.key]
		if gMap == nil {
			continue
		}

		// Sort group keys for deterministic output
		gKeys := make([]string, 0, len(gMap))
		for k := range gMap {
			gKeys = append(gKeys, k)
		}
		sort.Strings(gKeys)

		for _, gKey := range gKeys {
			rState := gMap[gKey]
			row := renderRow(vs.view.GroupBy, rState, vs.view.Aggregates)
			row["window_start"] = sw.window.Start.Format(time.RFC3339)
			row["window_end"] = sw.window.End.Format(time.RFC3339)
			row["window_key"] = sw.key
			result = append(result, row)
		}
	}

	if result == nil {
		return make([]map[string]any, 0)
	}
	return result
}

// GetFilteredRows renders only rows matching the given filter column and value with optional projection,
// avoiding mass map allocations for non-matching rows and terminating early when limit is satisfied.
func (vs *ViewState) GetFilteredRows(filterCol, filterVal string, columns []string, limit int) []map[string]any {
	vs.mu.RLock()
	defer vs.mu.RUnlock()

	var colMap map[string]bool
	allCols := len(columns) == 0 || (len(columns) == 1 && columns[0] == "*")
	if !allCols {
		colMap = make(map[string]bool, len(columns)*2)
		for _, c := range columns {
			colMap[c] = true
			colMap[strings.ToLower(c)] = true
		}
	}

	if vs.view.Window == nil {
		// Fast-path: point lookup by group key if filtering by group_by column
		if filterCol != "" && strings.EqualFold(filterCol, vs.view.GroupBy) && filterVal != "" {
			if rState, exists := vs.rows[filterVal]; exists {
				return []map[string]any{renderRowProjected(vs.view.GroupBy, rState, vs.view.Aggregates, colMap)}
			}
			// Fallback: check if numeric groupVal matches filterVal formatted differently
			for k, rState := range vs.rows {
				if matchValue(rState.groupVal, filterVal) || k == filterVal {
					return []map[string]any{renderRowProjected(vs.view.GroupBy, rState, vs.view.Aggregates, colMap)}
				}
			}
			return make([]map[string]any, 0)
		}

		// Iterative filter
		capEst := len(vs.rows)
		if limit > 0 && limit < capEst {
			capEst = limit
		}
		result := make([]map[string]any, 0, capEst)

		for k, rState := range vs.rows {
			if limit > 0 && len(result) >= limit {
				break
			}
			if filterCol != "" && filterVal != "" {
				if strings.EqualFold(filterCol, vs.view.GroupBy) {
					if k != filterVal && !matchValue(rState.groupVal, filterVal) {
						continue
					}
				} else {
					var acc *accumulator
					for _, agg := range vs.view.Aggregates {
						if strings.EqualFold(agg.As, filterCol) {
							acc = rState.accumulators[agg.As]
							break
						}
					}
					if acc == nil || !matchAccumulatorValue(acc, filterVal) {
						continue
					}
				}
			}
			result = append(result, renderRowProjected(vs.view.GroupBy, rState, vs.view.Aggregates, colMap))
		}
		return result
	}

	// Windowed view rows
	type sortableWindow struct {
		key    string
		window models.Window
	}
	sortedWindows := make([]sortableWindow, 0, len(vs.windows))
	for k, w := range vs.windows {
		if filterCol == "window_start" && w.Start.Format(time.RFC3339) != filterVal {
			continue
		}
		if filterCol == "window_end" && w.End.Format(time.RFC3339) != filterVal {
			continue
		}
		sortedWindows = append(sortedWindows, sortableWindow{key: k, window: w})
	}
	sort.Slice(sortedWindows, func(i, j int) bool {
		if sortedWindows[i].window.Start.Equal(sortedWindows[j].window.Start) {
			return sortedWindows[i].window.End.Before(sortedWindows[j].window.End)
		}
		return sortedWindows[i].window.Start.Before(sortedWindows[j].window.Start)
	})

	var result []map[string]any
	for _, sw := range sortedWindows {
		if limit > 0 && len(result) >= limit {
			break
		}
		gMap := vs.windowRows[sw.key]
		if gMap == nil {
			continue
		}

		if filterCol != "" && strings.EqualFold(filterCol, vs.view.GroupBy) && filterVal != "" {
			if rState, exists := gMap[filterVal]; exists {
				row := renderRowProjected(vs.view.GroupBy, rState, vs.view.Aggregates, colMap)
				if allCols || colMap["window_start"] || colMap["WINDOW_START"] {
					row["window_start"] = sw.window.Start.Format(time.RFC3339)
				}
				if allCols || colMap["window_end"] || colMap["WINDOW_END"] {
					row["window_end"] = sw.window.End.Format(time.RFC3339)
				}
				if allCols || colMap["window_key"] || colMap["WINDOW_KEY"] {
					row["window_key"] = sw.key
				}
				result = append(result, row)
			} else {
				for _, rState := range gMap {
					if matchValue(rState.groupVal, filterVal) {
						row := renderRowProjected(vs.view.GroupBy, rState, vs.view.Aggregates, colMap)
						if allCols || colMap["window_start"] || colMap["WINDOW_START"] {
							row["window_start"] = sw.window.Start.Format(time.RFC3339)
						}
						if allCols || colMap["window_end"] || colMap["WINDOW_END"] {
							row["window_end"] = sw.window.End.Format(time.RFC3339)
						}
						if allCols || colMap["window_key"] || colMap["WINDOW_KEY"] {
							row["window_key"] = sw.key
						}
						result = append(result, row)
						break
					}
				}
			}
			continue
		}

		gKeys := make([]string, 0, len(gMap))
		for k := range gMap {
			gKeys = append(gKeys, k)
		}
		sort.Strings(gKeys)

		for _, gKey := range gKeys {
			if limit > 0 && len(result) >= limit {
				break
			}
			rState := gMap[gKey]
			if filterCol != "" && filterVal != "" && !strings.EqualFold(filterCol, "window_start") && !strings.EqualFold(filterCol, "window_end") {
				var acc *accumulator
				for _, agg := range vs.view.Aggregates {
					if strings.EqualFold(agg.As, filterCol) {
						acc = rState.accumulators[agg.As]
						break
					}
				}
				if acc == nil || !matchAccumulatorValue(acc, filterVal) {
					continue
				}
			}

			row := renderRowProjected(vs.view.GroupBy, rState, vs.view.Aggregates, colMap)
			if allCols || colMap["window_start"] {
				row["window_start"] = sw.window.Start.Format(time.RFC3339)
			}
			if allCols || colMap["window_end"] {
				row["window_end"] = sw.window.End.Format(time.RFC3339)
			}
			if allCols || colMap["window_key"] {
				row["window_key"] = sw.key
			}
			result = append(result, row)
		}
	}

	if result == nil {
		return make([]map[string]any, 0)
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

	if vs.view.Window == nil {
		result := make([]models.PersistedRowState, 0, len(vs.rows))
		for gKey, rState := range vs.rows {
			result = append(result, snapshotRowState(gKey, rState.groupVal, nil, nil, "", rState))
		}
		return result
	}

	var result []models.PersistedRowState
	for wKey, gMap := range vs.windowRows {
		w := vs.windows[wKey]
		wStart := w.Start
		wEnd := w.End
		for gKey, rState := range gMap {
			result = append(result, snapshotRowState(gKey, rState.groupVal, &wStart, &wEnd, wKey, rState))
		}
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

		if s.WindowKey != "" || s.WindowStart != nil {
			// Windowed state restoration
			wKey := s.WindowKey
			if wKey == "" && s.WindowStart != nil && s.WindowEnd != nil {
				wKey = models.Window{Start: *s.WindowStart, End: *s.WindowEnd}.Key()
			}
			gMap, exists := vs.windowRows[wKey]
			if !exists {
				gMap = make(map[string]*rowState)
				vs.windowRows[wKey] = gMap
				if s.WindowStart != nil && s.WindowEnd != nil {
					vs.windows[wKey] = models.Window{Start: *s.WindowStart, End: *s.WindowEnd}
				}
			}
			gMap[s.GroupKey] = rState
		} else {
			// Lifetime state restoration
			vs.rows[s.GroupKey] = rState
		}
	}
}

// Helper methods

func newRowState(groupVal any, aggs []models.AggregateDefinition) *rowState {
	r := &rowState{
		groupVal:     groupVal,
		accumulators: make(map[string]*accumulator, len(aggs)),
	}
	for _, agg := range aggs {
		r.accumulators[agg.As] = &accumulator{
			min: math.MaxFloat64,
			max: -math.MaxFloat64,
		}
	}
	return r
}

func cloneOrInitRowState(existing *rowState, groupVal any, aggs []models.AggregateDefinition) *rowState {
	if existing == nil {
		return newRowState(groupVal, aggs)
	}

	cloned := &rowState{
		groupVal:     existing.groupVal,
		accumulators: make(map[string]*accumulator, len(existing.accumulators)),
	}
	for k, v := range existing.accumulators {
		cloned.accumulators[k] = &accumulator{
			count:  v.count,
			sum:    v.sum,
			min:    v.min,
			max:    v.max,
			hasVal: v.hasVal,
		}
	}
	return cloned
}

func updateRowState(rState *rowState, aggs []models.AggregateDefinition, payload map[string]any) {
	for _, agg := range aggs {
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
}

func snapshotRowState(groupKey string, groupVal any, wStart, wEnd *time.Time, wKey string, r *rowState) models.PersistedRowState {
	accs := make(map[string]models.AccumulatorSnapshot, len(r.accumulators))
	for alias, acc := range r.accumulators {
		accs[alias] = models.AccumulatorSnapshot{
			Count:  acc.count,
			Sum:    acc.sum,
			Min:    acc.min,
			Max:    acc.max,
			HasVal: acc.hasVal,
		}
	}

	return models.PersistedRowState{
		GroupKey:     groupKey,
		GroupVal:     groupVal,
		WindowStart:  wStart,
		WindowEnd:    wEnd,
		WindowKey:    wKey,
		Accumulators: accs,
	}
}

func snapshotRowStateWithDelta(groupKey string, groupVal any, wStart, wEnd *time.Time, wKey string, oldR, newR *rowState, payload map[string]any, aggs []models.AggregateDefinition) models.PersistedRowState {
	snap := snapshotRowState(groupKey, groupVal, wStart, wEnd, wKey, newR)
	deltas := make(map[string]models.AccumulatorSnapshot, len(aggs))
	for _, agg := range aggs {
		alias := agg.As
		var oldCount int64
		var oldSum float64
		if oldR != nil {
			if oldAcc := oldR.accumulators[alias]; oldAcc != nil {
				oldCount = oldAcc.count
				oldSum = oldAcc.sum
			}
		}
		newAcc := newR.accumulators[alias]
		dCount := int64(0)
		dSum := float64(0)
		if newAcc != nil {
			dCount = newAcc.count - oldCount
			dSum = newAcc.sum - oldSum
		}

		var dMin, dMax float64 = math.MaxFloat64, -math.MaxFloat64
		var hasVal bool = false
		if agg.Field != "" {
			if numVal, ok := extractNumeric(payload[agg.Field]); ok {
				dMin = numVal
				dMax = numVal
				hasVal = true
			}
		} else if agg.Function == "count" {
			hasVal = true
		}

		deltas[alias] = models.AccumulatorSnapshot{
			Count:  dCount,
			Sum:    dSum,
			Min:    dMin,
			Max:    dMax,
			HasVal: hasVal,
		}
	}
	snap.Deltas = deltas
	return snap
}

func renderRow(groupBy string, rState *rowState, aggs []models.AggregateDefinition) map[string]any {
	row := make(map[string]any)
	if groupBy != "" {
		row[groupBy] = rState.groupVal
	}

	for _, agg := range aggs {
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
	return row
}

func renderRowProjected(groupBy string, rState *rowState, aggs []models.AggregateDefinition, projectedCols map[string]bool) map[string]any {
	if projectedCols == nil {
		return renderRow(groupBy, rState, aggs)
	}

	row := make(map[string]any, len(projectedCols))
	if groupBy != "" && (projectedCols[groupBy] || projectedCols[strings.ToLower(groupBy)]) {
		row[groupBy] = rState.groupVal
	}

	for _, agg := range aggs {
		if !projectedCols[agg.As] && !projectedCols[strings.ToLower(agg.As)] {
			continue
		}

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
	return row
}

func matchAccumulatorValue(acc *accumulator, target string) bool {
	if !acc.hasVal {
		return target == "null" || target == ""
	}
	targetFloat, err := strconv.ParseFloat(target, 64)
	isNum := err == nil

	// Check count
	if isNum && float64(acc.count) == targetFloat {
		return true
	}
	if strconv.FormatInt(acc.count, 10) == target {
		return true
	}

	// Check sum
	if isNum && acc.sum == targetFloat {
		return true
	}
	if strconv.FormatFloat(acc.sum, 'f', -1, 64) == target {
		return true
	}

	// Check avg
	if acc.count > 0 {
		avg := math.Round((acc.sum/float64(acc.count))*1000) / 1000
		if isNum && avg == targetFloat {
			return true
		}
		if strconv.FormatFloat(avg, 'f', -1, 64) == target {
			return true
		}
	}

	// Check min
	if acc.min != math.MaxFloat64 {
		if isNum && acc.min == targetFloat {
			return true
		}
		if strconv.FormatFloat(acc.min, 'f', -1, 64) == target {
			return true
		}
	}

	// Check max
	if acc.max != -math.MaxFloat64 {
		if isNum && acc.max == targetFloat {
			return true
		}
		if strconv.FormatFloat(acc.max, 'f', -1, 64) == target {
			return true
		}
	}

	return false
}

func matchValue(val any, target string) bool {
	if val == nil {
		return target == "null" || target == ""
	}
	switch v := val.(type) {
	case string:
		return strings.EqualFold(v, target)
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

// PruneExpiredWindows removes windows whose End timestamp is before the cutoff.
// Returns the count of pruned windows.
func (vs *ViewState) PruneExpiredWindows(cutoff time.Time) int {
	vs.mu.Lock()
	defer vs.mu.Unlock()

	if vs.view.Window == nil {
		return 0
	}

	pruned := 0
	for wKey, w := range vs.windows {
		if w.End.Before(cutoff) {
			delete(vs.windowRows, wKey)
			delete(vs.windows, wKey)
			pruned++
		}
	}
	return pruned
}

