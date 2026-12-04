package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// CurrentVersion is the schema version for RuntimeState.
const CurrentVersion = 1

// FanState captures the persisted fan control state across restarts.
type FanState struct {
	Running     bool      `json:"running"`
	Mode        string    `json:"mode"`
	ManualSpeed int       `json:"manual_speed"`
	LastSpeed   int       `json:"last_speed"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ActiveWorkoutState identifies an in-progress workout JSONL session.
type ActiveWorkoutState struct {
	ID        string    `json:"id"`
	StartedAt time.Time `json:"started_at"`
}

// RuntimeState is the runtime state persisted to state.json separately from user config.
type RuntimeState struct {
	Version       int                 `json:"version"`
	Fan           FanState            `json:"fan"`
	ActiveWorkout *ActiveWorkoutState `json:"active_workout,omitempty"`
	UpdatedAt     time.Time           `json:"updated_at"`
}

// DefaultPath returns the runtime state file path alongside workoutsDir
// (e.g. ~/.local/share/opendraft/state.json).
func DefaultPath(workoutsDir string) string {
	cleaned := filepath.Clean(workoutsDir)
	return filepath.Join(filepath.Dir(cleaned), "state.json")
}

// Load reads RuntimeState from path. When the file does not exist, it returns
// a zero RuntimeState with CurrentVersion, exists=false, and nil error.
func Load(path string) (RuntimeState, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return RuntimeState{Version: CurrentVersion}, false, nil
		}
		return RuntimeState{}, false, fmt.Errorf("read runtime state %q: %w", path, err)
	}
	var st RuntimeState
	if err := json.Unmarshal(data, &st); err != nil {
		return RuntimeState{}, false, fmt.Errorf("parse runtime state %q: %w", path, err)
	}
	if st.Version == 0 {
		st.Version = CurrentVersion
	}
	return st, true, nil
}

// Save atomically writes st as indented JSON to path via a temp file and rename.
func Save(path string, st RuntimeState) error {
	if st.Version == 0 {
		st.Version = CurrentVersion
	}
	if st.UpdatedAt.IsZero() {
		st.UpdatedAt = time.Now().UTC()
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create runtime state dir %q: %w", dir, err)
	}

	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode runtime state: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp runtime state file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp runtime state: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp runtime state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp runtime state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp runtime state: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename runtime state to %q: %w", path, err)
	}
	return nil
}
