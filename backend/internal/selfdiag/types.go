// Package selfdiag coordinates bounded, read-only diagnostics independently of
// the chat model. Hosts own all inputs, queries, projections and network targets.
package selfdiag

import (
	"context"
	support "github.com/mumg/ai_secretary/windows/diagnostics"
	"time"
)

type Request struct {
	Action          string   `json:"action"`
	Cursor          string   `json:"cursor,omitempty"`
	CheckIDs        []string `json:"check_ids,omitempty"`
	CheckID         string   `json:"check_id,omitempty"`
	Target          int      `json:"target,omitempty"`
	CatalogRevision uint64   `json:"catalog_revision,omitempty"`
	Role            string   `json:"role,omitempty"`
	BaselineID      string   `json:"baseline_id,omitempty"`
	CurrentID       string   `json:"current_id,omitempty"`
	JobID           string   `json:"job_id,omitempty"`
}
type Metric struct {
	Type string `json:"type"`
	Unit string `json:"unit"`
}
type Definition struct {
	StableID         string            `json:"-"`
	PackageID        string            `json:"package_id,omitempty"`
	PackageVersion   string            `json:"package_version,omitempty"`
	FunctionID       string            `json:"function_id,omitempty"`
	Data             any               `json:"-"`
	ID               string            `json:"check_id"`
	Version          int               `json:"version"`
	Name             string            `json:"name"`
	Instructions     string            `json:"instructions"`
	Platform         string            `json:"platform"`
	Placement        string            `json:"placement"`
	Kind             string            `json:"kind"`
	Dependencies     []string          `json:"dependencies"`
	Metrics          map[string]Metric `json:"metrics"`
	Target           int               `json:"target,omitempty"`
	SourceSlot       int               `json:"source_slot,omitempty"`
	TimeoutSeconds   int               `json:"timeout_seconds"`
	Cost             string            `json:"cost"`
	SyntheticInput   string            `json:"synthetic_input,omitempty"`
	TemporaryChanges string            `json:"temporary_changes,omitempty"`
	Supported        bool              `json:"supported"`
	Available        bool              `json:"available"`
	Reason           string            `json:"reason_code"`
	MaxCalls         int               `json:"max_calls_per_session"`
}
type DiagnosticPermissions struct {
	Read    bool `json:"system_diagnostics_read"`
	Repairs bool `json:"repairs"`
}
type Catalog struct {
	ToolVersion     int                   `json:"tool_version"`
	ExecutorVersion string                `json:"executor_version"`
	Permissions     DiagnosticPermissions `json:"permissions"`
	Revision        uint64                `json:"catalog_revision"`
	Platform        string                `json:"platform"`
	Placement       string                `json:"placement"`
	Checks          []Definition          `json:"checks"`
	LogRoles        []string              `json:"log_roles"`
	Truncated       bool                  `json:"truncated"`
	SchemaMin       int64                 `json:"schema_min"`
	SchemaMax       int64                 `json:"schema_max"`
}
type Observation struct {
	ID              string           `json:"check_id"`
	Version         int              `json:"version"`
	Target          int              `json:"target,omitempty"`
	ObservedAt      time.Time        `json:"observed_at"`
	DurationMS      int64            `json:"duration_ms"`
	Status          string           `json:"status"`
	Reason          string           `json:"reason_code"`
	Metrics         map[string]int64 `json:"metrics,omitempty"`
	BlockedBy       []string         `json:"blocked_by,omitempty"`
	Truncated       bool             `json:"truncated"`
	ScanLimited     bool             `json:"scan_limited"`
	Withheld        *int64           `json:"withheld,omitempty"`
	WindowStart     *time.Time       `json:"window_start,omitempty"`
	WindowEnd       *time.Time       `json:"window_end,omitempty"`
	CounterAccuracy string           `json:"counter_accuracy"`
}
type Finding struct {
	RuleID         string   `json:"rule_id"`
	Severity       string   `json:"severity"`
	Evidence       []string `json:"evidence"`
	Recommendation string   `json:"recommendation_code"`
}
type Snapshot struct {
	ID               string        `json:"snapshot_id"`
	DiagnosticID     string        `json:"diagnostic_id"`
	StartedAt        time.Time     `json:"started_at"`
	FinishedAt       time.Time     `json:"finished_at"`
	ExpiresAt        time.Time     `json:"expires_at"`
	Scope            string        `json:"scope"`
	CatalogRevision  uint64        `json:"catalog_revision"`
	Checks           []Observation `json:"checks"`
	Findings         []Finding     `json:"findings"`
	CoverageComplete bool          `json:"coverage_complete"`
	Limitations      []string      `json:"coverage_limitations"`
}
type Delta struct {
	CheckID string `json:"check_id"`
	Metric  string `json:"metric"`
	Change  int64  `json:"change"`
	Type    string `json:"type"`
}
type Comparison struct {
	BaselineID     string  `json:"baseline_id"`
	CurrentID      string  `json:"current_id"`
	IntervalMS     int64   `json:"interval_ms"`
	Deltas         []Delta `json:"deltas"`
	Interpretation string  `json:"interpretation_code"`
}
type LogPage struct {
	Role        string             `json:"role"`
	Entries     []support.LogEntry `json:"entries"`
	Metrics     map[string]int64   `json:"metrics"`
	NextCursor  string             `json:"next_cursor,omitempty"`
	WindowStart *time.Time         `json:"window_start,omitempty"`
	WindowEnd   *time.Time         `json:"window_end,omitempty"`
}
type Reply struct {
	Version      int         `json:"schema_version"`
	Status       string      `json:"status"`
	Reason       string      `json:"reason_code"`
	DiagnosticID string      `json:"diagnostic_id,omitempty"`
	JobID        string      `json:"job_id,omitempty"`
	State        string      `json:"state,omitempty"`
	ExpiresAt    *time.Time  `json:"expires_at,omitempty"`
	RetryAfterMS int         `json:"retry_after_ms,omitempty"`
	Catalog      *Catalog    `json:"capabilities,omitempty"`
	NextCursor   string      `json:"next_cursor,omitempty"`
	Snapshot     *Snapshot   `json:"snapshot,omitempty"`
	Comparison   *Comparison `json:"comparison,omitempty"`
	Logs         *LogPage    `json:"logs,omitempty"`
	Limits       *Limits     `json:"limits,omitempty"`
}
type Limits struct {
	Checks           int `json:"checks"`
	LogPages         int `json:"log_pages"`
	SessionSeconds   int `json:"session_seconds"`
	Parallel         int `json:"parallel"`
	SnapshotSeconds  int `json:"snapshot_seconds"`
	RetentionSeconds int `json:"retention_seconds"`
}

func DefaultLimits() Limits { return Limits{20, 5, 180, 2, 90, 900} }

type Host interface {
	Catalog(context.Context) (Catalog, error)
	Check(context.Context, Definition) Observation
	Logs(context.Context, string, int) (LogPage, error)
}
type Audit interface{ Append(string, any) error }
type Options struct {
	Lease   func() (func(), error)
	Host    func(string) Host
	Allowed func(string) bool
	Audit   Audit
	Limits  Limits
	Now     func() time.Time
}
