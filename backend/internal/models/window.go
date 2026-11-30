package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalidWindowDuration = errors.New("window duration must be greater than zero")
	ErrInvalidSlideInterval  = errors.New("slide interval must be greater than zero and not exceed window duration")
	ErrSlideTooSmall         = errors.New("slide interval is too small relative to duration (max 1000 overlapping windows permitted)")
	ErrInvalidWindowType     = errors.New("window type must be 'tumbling' or 'sliding'")
)

// WindowType classifies the temporal windowing algorithm.
type WindowType string

const (
	WindowTypeTumbling WindowType = "tumbling"
	WindowTypeSliding  WindowType = "sliding"
)

// WindowDefinition defines the temporal window parameters for a materialized view.
type WindowDefinition struct {
	Type            WindowType    `json:"type"`                       // "tumbling" or "sliding"
	Duration        time.Duration `json:"duration"`                   // length of the window
	Slide           time.Duration `json:"slide,omitempty"`            // slide interval for sliding windows
	AllowedLateness time.Duration `json:"allowed_lateness,omitempty"` // allowed lateness past watermark before finalization
	LateEventPolicy string        `json:"late_event_policy,omitempty"`// "update", "drop", "dead_letter"
}

// Window represents a discrete, half-open temporal interval [Start, End).
// An event with EventTime t belongs to the window if and only if Start <= t < End.
type Window struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Contains returns true if eventTime falls inside the half-open interval [Start, End).
func (w Window) Contains(eventTime time.Time) bool {
	t := eventTime.UTC()
	return !t.Before(w.Start) && t.Before(w.End)
}

// Key returns a canonical string representation of the window interval in UTC.
func (w Window) Key() string {
	return fmt.Sprintf("[%s,%s)", w.Start.Format(time.RFC3339Nano), w.End.Format(time.RFC3339Nano))
}

// String implements fmt.Stringer.
func (w Window) String() string {
	return w.Key()
}

// Validate verifies that the window definition has valid, bounded parameters.
func (def *WindowDefinition) Validate() error {
	if def.Type != WindowTypeTumbling && def.Type != WindowTypeSliding {
		return fmt.Errorf("%w: got '%s'", ErrInvalidWindowType, def.Type)
	}

	if def.Duration <= 0 {
		return fmt.Errorf("%w: got %v", ErrInvalidWindowDuration, def.Duration)
	}

	if def.Type == WindowTypeSliding {
		if def.Slide <= 0 {
			return fmt.Errorf("%w: got %v", ErrInvalidSlideInterval, def.Slide)
		}
		if def.Slide > def.Duration {
			return fmt.Errorf("%w: slide interval (%v) cannot exceed window duration (%v)", ErrInvalidSlideInterval, def.Slide, def.Duration)
		}
		// Guard against unbounded window explosion (e.g. 1 hour duration with 1 millisecond slide)
		if def.Duration/def.Slide > 1000 {
			return fmt.Errorf("%w: duration/slide ratio (%d) exceeds limit of 1000", ErrSlideTooSmall, def.Duration/def.Slide)
		}
	} else {
		// For tumbling windows, slide is identical to duration
		def.Slide = def.Duration
	}

	if def.AllowedLateness < 0 {
		def.AllowedLateness = 0
	}

	if def.LateEventPolicy == "" {
		def.LateEventPolicy = "update"
	}

	return nil
}

// AssignWindows returns all valid temporal windows [Start, End) that contain the given eventTime.
func (def *WindowDefinition) AssignWindows(eventTime time.Time) ([]Window, error) {
	if err := def.Validate(); err != nil {
		return nil, err
	}

	switch def.Type {
	case WindowTypeTumbling:
		w, err := AssignTumblingWindow(eventTime, def.Duration)
		if err != nil {
			return nil, err
		}
		return []Window{w}, nil
	case WindowTypeSliding:
		return AssignSlidingWindows(eventTime, def.Duration, def.Slide)
	default:
		return nil, ErrInvalidWindowType
	}
}

// AssignTumblingWindow assigns a timestamp to its deterministic tumbling window [Start, End).
// Boundaries are aligned to integer multiples of duration relative to Unix epoch UTC.
// Formula: Start = floor(eventTime / duration) * duration
// Half-open interval: Start <= eventTime < End.
func AssignTumblingWindow(eventTime time.Time, duration time.Duration) (Window, error) {
	if duration <= 0 {
		return Window{}, ErrInvalidWindowDuration
	}

	t := eventTime.UTC()
	tNano := t.UnixNano()
	durNano := duration.Nanoseconds()

	// Integer division alignment handling timestamps before and after Unix epoch
	startNano := (tNano / durNano) * durNano
	if tNano < 0 && (tNano%durNano != 0) {
		startNano -= durNano
	}

	start := time.Unix(0, startNano).UTC()
	end := start.Add(duration)

	return Window{
		Start: start,
		End:   end,
	}, nil
}

// AssignSlidingWindows assigns a timestamp to all overlapping sliding windows [Start, End) that contain it.
// Each window boundary is aligned to a multiple of slide interval relative to Unix epoch UTC.
// An event belongs to a sliding window if and only if Start <= eventTime < End.
func AssignSlidingWindows(eventTime time.Time, duration time.Duration, slide time.Duration) ([]Window, error) {
	if duration <= 0 {
		return nil, ErrInvalidWindowDuration
	}
	if slide <= 0 || slide > duration {
		return nil, ErrInvalidSlideInterval
	}
	if duration/slide > 1000 {
		return nil, ErrSlideTooSmall
	}

	t := eventTime.UTC()
	tNano := t.UnixNano()
	slideNano := slide.Nanoseconds()

	// The latest window start that is <= eventTime aligned to slide
	lastStartNano := (tNano / slideNano) * slideNano
	if tNano < 0 && (tNano%slideNano != 0) {
		lastStartNano -= slideNano
	}

	durNano := duration.Nanoseconds()
	windows := make([]Window, 0, (duration/slide)+1)

	// Traverse backwards while window still contains eventTime:
	// A window starting at wStart contains t if: wStart <= t < wStart + duration
	// which is equivalent to: wStart + duration > t
	for wStartNano := lastStartNano; wStartNano+durNano > tNano; wStartNano -= slideNano {
		wStart := time.Unix(0, wStartNano).UTC()
		wEnd := wStart.Add(duration)
		windows = append(windows, Window{
			Start: wStart,
			End:   wEnd,
		})
	}

	// Reverse to ensure chronological order of window start times
	for i, j := 0, len(windows)-1; i < j; i, j = i+1, j-1 {
		windows[i], windows[j] = windows[j], windows[i]
	}

	return windows, nil
}

// Custom JSON Marshaling / Unmarshaling for WindowDefinition to support readable duration strings like "10s", "1m", "1h"
type rawWindowDef struct {
	Type            WindowType `json:"type"`
	Duration        any        `json:"duration"`
	Slide           any        `json:"slide,omitempty"`
	AllowedLateness any        `json:"allowed_lateness,omitempty"`
	LateEventPolicy string     `json:"late_event_policy,omitempty"`
}

func (def *WindowDefinition) UnmarshalJSON(b []byte) error {
	var raw rawWindowDef
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}

	def.Type = raw.Type
	def.LateEventPolicy = raw.LateEventPolicy

	dur, err := parseFlexibleDuration(raw.Duration)
	if err != nil {
		return fmt.Errorf("invalid duration: %w", err)
	}
	def.Duration = dur

	if raw.Slide != nil {
		slide, err := parseFlexibleDuration(raw.Slide)
		if err != nil {
			return fmt.Errorf("invalid slide: %w", err)
		}
		def.Slide = slide
	}

	if raw.AllowedLateness != nil {
		late, err := parseFlexibleDuration(raw.AllowedLateness)
		if err != nil {
			return fmt.Errorf("invalid allowed_lateness: %w", err)
		}
		def.AllowedLateness = late
	}

	return nil
}

func (def WindowDefinition) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{
		"type":                  def.Type,
		"duration":              def.Duration.String(),
		"duration_nanos":        def.Duration.Nanoseconds(),
		"slide":                 def.Slide.String(),
		"slide_nanos":           def.Slide.Nanoseconds(),
		"allowed_lateness":      def.AllowedLateness.String(),
		"allowed_lateness_nanos": def.AllowedLateness.Nanoseconds(),
		"late_event_policy":     def.LateEventPolicy,
	})
}

func parseFlexibleDuration(val any) (time.Duration, error) {
	if val == nil {
		return 0, nil
	}
	switch v := val.(type) {
	case string:
		if v == "" {
			return 0, nil
		}
		return time.ParseDuration(v)
	case float64:
		// Interpreted as nanoseconds if integer, or seconds if small
		if v < 1e6 && v > 0 {
			return time.Duration(v * float64(time.Second)), nil
		}
		return time.Duration(v), nil
	case int64:
		return time.Duration(v), nil
	default:
		return 0, fmt.Errorf("unsupported duration type %T", val)
	}
}
