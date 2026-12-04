package web

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/state"
	"github.com/bfarka/opendraft/internal/workout"
)

func TestBridgePersistStateAndResumeWorkout(t *testing.T) {
	dir := t.TempDir()
	workoutsDir := filepath.Join(dir, "workouts")
	statePath := state.DefaultPath(workoutsDir)

	store := workout.NewStore(workoutsDir)
	rec := workout.NewRecorder(store)
	rec.SetMinDuration(0)

	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 160, MinSpeed: 20, MaxSpeed: 100}, nil)
	bridge := NewBridge(context.Background(), loop, "", config.Default())
	bridge.SetWorkout(store, rec)
	bridge.SetStatePath(statePath)

	// Start -> persists running=true and active_workout
	st := bridge.Start()
	if !st.Running || st.RecordingWorkoutID == "" {
		t.Fatalf("expected running and recording workout, got %+v", st)
	}
	firstID := st.RecordingWorkoutID

	persisted, exists, err := state.Load(statePath)
	if err != nil || !exists {
		t.Fatalf("state.Load() exists=%v err=%v", exists, err)
	}
	if !persisted.Fan.Running || persisted.ActiveWorkout == nil || persisted.ActiveWorkout.ID != firstID {
		t.Fatalf("unexpected persisted state after Start: %+v", persisted)
	}

	// SetManualSpeed -> persists MANUAL mode and manual_speed
	if _, err := bridge.SetManualSpeed(55); err != nil {
		t.Fatalf("SetManualSpeed(55) error: %v", err)
	}
	persisted, _, err = state.Load(statePath)
	if err != nil {
		t.Fatalf("state.Load() error: %v", err)
	}
	if persisted.Fan.Mode != "MANUAL" || persisted.Fan.ManualSpeed != 55 {
		t.Fatalf("expected MANUAL/55, got %+v", persisted.Fan)
	}

	// Stop -> persists running=false, clears active_workout, preserves mode and manual_speed
	st = bridge.Stop()
	if st.Running || st.RecordingWorkoutID != "" {
		t.Fatalf("expected stopped and no recording, got %+v", st)
	}
	persisted, _, err = state.Load(statePath)
	if err != nil {
		t.Fatalf("state.Load() error: %v", err)
	}
	if persisted.Fan.Running || persisted.ActiveWorkout != nil {
		t.Fatalf("expected running=false and nil ActiveWorkout after Stop, got %+v", persisted)
	}
	if persisted.Fan.Mode != "MANUAL" || persisted.Fan.ManualSpeed != 55 {
		t.Fatalf("expected preserved mode=MANUAL manual_speed=55 after Stop, got %+v", persisted.Fan)
	}

	// Detach + ResumeWorkout flow
	bridge.Start()
	activeID := bridge.Snapshot().RecordingWorkoutID
	if err := rec.Detach(); err != nil {
		t.Fatalf("Detach() error: %v", err)
	}

	rec2 := workout.NewRecorder(store)
	rec2.SetMinDuration(0)
	loop2 := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 160, MinSpeed: 20, MaxSpeed: 100}, nil)
	loop2.Restore(control.RestoredState{Mode: control.ModeManual, ManualSpeed: 55, LastSpeed: 55})
	loop2.Start(context.Background())

	bridge2 := NewBridge(context.Background(), loop2, "", config.Default())
	bridge2.SetWorkout(store, rec2)
	resumed, err := bridge2.ResumeWorkout(activeID, 15*time.Minute)
	if err != nil || !resumed {
		t.Fatalf("ResumeWorkout(%q) = (%v, %v), want (true, nil)", activeID, resumed, err)
	}
	snap2 := bridge2.Snapshot()
	if snap2.RecordingWorkoutID != activeID {
		t.Fatalf("Snapshot().RecordingWorkoutID = %q, want %q", snap2.RecordingWorkoutID, activeID)
	}
	_ = rec2.Close()
}
