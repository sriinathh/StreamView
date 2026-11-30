package models

import "time"

type EventSchema struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Version    int       `json:"version"`
	Definition string    `json:"definition"`
	CreatedAt  time.Time `json:"created_at"`
}

type PipelineNode struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	Icon  string  `json:"icon"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type Pipeline struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Nodes     []PipelineNode `json:"nodes"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type DeadLetterEvent struct {
	ID            string     `json:"id"`
	StreamID      string     `json:"stream_id"`
	Payload       string     `json:"payload"`
	Category      string     `json:"category"`
	Error         string     `json:"error"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	CreatedAt     time.Time  `json:"created_at"`
	LastAttemptAt *time.Time `json:"last_attempt_at,omitempty"`
}

type ReplayJob struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"-"`
	StreamID    string    `json:"stream_id"`
	Status      string    `json:"status"`
	Total       int       `json:"total"`
	Processed   int       `json:"processed"`
	FromOffset  int       `json:"from_offset"`
	ToOffset    int       `json:"to_offset"`
	Speed       string    `json:"speed"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
	Error       string    `json:"error,omitempty"`
}

type Insight struct {
	ID              string `json:"id"`
	Category        string `json:"category"`
	Severity        string `json:"severity"`
	Title           string `json:"title"`
	Description     string `json:"description"`
	MetricTarget    string `json:"metricTarget"`
	SuggestedAction string `json:"suggestedAction"`
	ActionRoute     string `json:"actionRoute"`
}
