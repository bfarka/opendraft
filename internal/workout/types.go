package workout

import (
	"time"

	"github.com/bfarka/opendraft/internal/control"
)

// SchemaVersion is the current JSONL workout schema version.
const SchemaVersion = 1

// RecordType identifies the kind of JSON object on a JSONL line.
type RecordType string

const (
	RecordHeader  RecordType = "header"
	RecordSample  RecordType = "sample"
	RecordSummary RecordType = "summary"
	// RecordSeries is reserved for high-frequency waveform streams (e.g. Polar H10 130Hz ECG).
	RecordSeries RecordType = "series"
)

// DeviceMeta describes a sensor or fan device associated with a workout.
type DeviceMeta struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name,omitempty"`
	Host       string `json:"host,omitempty"`
	Model      string `json:"model,omitempty"`
	BatteryPct *int   `json:"battery_pct,omitempty"`
}

// CurveMeta records the HR-to-fan mapping configuration active at workout start.
type CurveMeta struct {
	MinHR         uint8 `json:"min_hr"`
	MaxHR         uint8 `json:"max_hr"`
	MinSpeed      int   `json:"min_speed"`
	MaxSpeed      int   `json:"max_speed"`
	WindowSeconds int   `json:"window_seconds"`
	Percentile    int   `json:"percentile"`
}

// Header is the first line written to a workout JSONL file.
type Header struct {
	Type          RecordType  `json:"type"`
	SchemaVersion int         `json:"schema_version"`
	ID            string      `json:"id"`
	StartedAt     time.Time   `json:"started_at"`
	AppVersion    string      `json:"app_version,omitempty"`
	HRDevice      *DeviceMeta `json:"hr_device,omitempty"`
	FanDevice     *DeviceMeta `json:"fan_device,omitempty"`
	Curve         *CurveMeta  `json:"curve,omitempty"`
}

// Sample represents a 1 Hz point-in-time snapshot of workout metrics.
type Sample struct {
	Type        RecordType         `json:"type"`
	Timestamp   time.Time          `json:"ts"`
	ElapsedSec  int                `json:"elapsed_s"`
	Mode        string             `json:"mode"`
	HRConnected bool               `json:"hr_connected"`
	Metrics     map[string]float64 `json:"metrics"`
}

// Series represents a high-frequency waveform or burst stream (e.g. ECG, R-R intervals).
type Series struct {
	Type         RecordType `json:"type"`
	Timestamp    time.Time  `json:"ts"`
	Stream       string     `json:"stream"`
	SampleRateHz int        `json:"sample_rate_hz,omitempty"`
	Unit         string     `json:"unit,omitempty"`
	Values       []float64  `json:"values"`
}

// MetricStats holds aggregate statistics for a single metric key.
type MetricStats struct {
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Avg   float64 `json:"avg"`
	Count int     `json:"count"`
}

// Summary is written at the end of a workout JSONL file on clean stop.
type Summary struct {
	Type        RecordType             `json:"type"`
	EndedAt     time.Time              `json:"ended_at"`
	DurationSec int                    `json:"duration_s"`
	SampleCount int                    `json:"sample_count"`
	Stats       map[string]MetricStats `json:"stats"`
}

// WorkoutOverview is the lightweight summary returned when listing workouts.
type WorkoutOverview struct {
	ID          string                 `json:"id"`
	StartedAt   time.Time              `json:"started_at"`
	EndedAt     time.Time              `json:"ended_at"`
	DurationSec int                    `json:"duration_s"`
	SampleCount int                    `json:"sample_count"`
	HRDevice    *DeviceMeta            `json:"hr_device,omitempty"`
	FanDevice   *DeviceMeta            `json:"fan_device,omitempty"`
	Stats       map[string]MetricStats `json:"stats"`
	Incomplete  bool                   `json:"incomplete,omitempty"`
}

// WorkoutDetail is the full workout payload including all 1 Hz samples.
type WorkoutDetail struct {
	Header     Header   `json:"header"`
	Summary    Summary  `json:"summary"`
	Samples    []Sample `json:"samples"`
	Incomplete bool     `json:"incomplete,omitempty"`
}

// SessionMeta carries metadata and any extra sensor metrics for a recording session.
type SessionMeta struct {
	AppVersion   string
	HRDevice     *DeviceMeta
	FanDevice    *DeviceMeta
	Curve        *CurveMeta
	ExtraMetrics map[string]float64
}

// MetricsFromSnapshot builds a generic metrics map from a control.Snapshot and optional extra metrics.
func MetricsFromSnapshot(snap control.Snapshot, extra map[string]float64) map[string]float64 {
	m := make(map[string]float64, 4+len(extra))
	m["hr_bpm"] = float64(snap.BPM)
	m["effective_bpm"] = float64(snap.EffectiveBPM)
	m["fan_target_pct"] = float64(snap.TargetSpeed)
	m["fan_applied_pct"] = float64(snap.AppliedSpeed)
	for k, v := range extra {
		if k != "" {
			m[k] = v
		}
	}
	return m
}
