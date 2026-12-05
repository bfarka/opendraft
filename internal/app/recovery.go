package app

import (
	"fmt"
	"os"
	"time"

	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/state"
	"github.com/bfarka/opendraft/internal/workout"
)

// LoadAndNormalizeRuntimeState loads runtime state from statePath and clears
// stale running/active-workout state when the elapsed gap exceeds recoveryWindow.
func LoadAndNormalizeRuntimeState(statePath string, store *workout.Store, recoveryWindow time.Duration) (state.RuntimeState, bool) {
	st, exists, err := state.Load(statePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "opendraft: load runtime state failed: %v\n", err)
		return state.RuntimeState{}, false
	}
	if !exists {
		return st, false
	}
	ref := st.Fan.UpdatedAt
	if ref.IsZero() {
		ref = st.UpdatedAt
	}
	gap := time.Since(ref)
	if gap < 0 {
		gap = 0
	}
	if recoveryWindow > 0 && gap > recoveryWindow {
		st.Fan.Running = false
		st.Fan.LastSpeed = 0
		if st.ActiveWorkout != nil && st.ActiveWorkout.ID != "" {
			if store != nil {
				_ = store.FinalizeIncomplete(st.ActiveWorkout.ID, time.Time{})
			}
			st.ActiveWorkout = nil
		}
		now := time.Now().UTC()
		st.Fan.UpdatedAt = now
		st.UpdatedAt = now
		_ = state.Save(statePath, st)
	}
	return st, true
}

// BuildRuntimeState constructs a state.RuntimeState snapshot from the control loop and workout recorder.
func BuildRuntimeState(snap control.Snapshot, rec *workout.Recorder, now time.Time) state.RuntimeState {
	st := state.RuntimeState{
		Version: state.CurrentVersion,
		Fan: state.FanState{
			Running:     snap.Running,
			Mode:        string(snap.Mode),
			ManualSpeed: snap.ManualSpeed,
			LastSpeed:   snap.TargetSpeed,
			UpdatedAt:   now,
		},
		UpdatedAt: now,
	}
	if rec != nil {
		if active, ok := rec.Active(); ok {
			st.ActiveWorkout = &state.ActiveWorkoutState{
				ID:        active.ID,
				StartedAt: active.StartedAt,
			}
		}
	}
	return st
}

// SaveRuntimeState builds and atomically persists runtime state to statePath.
func SaveRuntimeState(statePath string, snap control.Snapshot, rec *workout.Recorder, now time.Time) error {
	if statePath == "" {
		return nil
	}
	return state.Save(statePath, BuildRuntimeState(snap, rec, now))
}
