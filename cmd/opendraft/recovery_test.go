package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/app"
	"github.com/bfarka/opendraft/internal/state"
	"github.com/bfarka/opendraft/internal/workout"
)

func TestLoadAndNormalizeRuntimeState(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name           string
		setup          func(t *testing.T, statePath string, store *workout.Store)
		recoveryWindow time.Duration
		wantExists     bool
		wantRunning    bool
		wantActiveID   string
		wantFinalized  bool
	}{
		{
			name:           "missing state file returns exists=false",
			setup:          func(t *testing.T, statePath string, store *workout.Store) {},
			recoveryWindow: 15 * time.Minute,
			wantExists:     false,
		},
		{
			name: "fresh state within recovery window preserves running and active workout",
			setup: func(t *testing.T, statePath string, store *workout.Store) {
				err := state.Save(statePath, state.RuntimeState{
					Version: state.CurrentVersion,
					Fan: state.FanState{
						Running:     true,
						Mode:        "AUTO",
						ManualSpeed: 40,
						LastSpeed:   70,
						UpdatedAt:   now.Add(-2 * time.Minute),
					},
					ActiveWorkout: &state.ActiveWorkoutState{
						ID:        "2026-12-04T10-00-00Z_fresh1",
						StartedAt: now.Add(-10 * time.Minute),
					},
					UpdatedAt: now.Add(-2 * time.Minute),
				})
				if err != nil {
					t.Fatal(err)
				}
			},
			recoveryWindow: 15 * time.Minute,
			wantExists:     true,
			wantRunning:    true,
			wantActiveID:   "2026-12-04T10-00-00Z_fresh1",
		},
		{
			name: "stale state beyond recovery window resets running and finalizes workout",
			setup: func(t *testing.T, statePath string, store *workout.Store) {
				id := "2026-12-04T09-00-00Z_stale1"
				if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
					t.Fatal(err)
				}
				content := `{"type":"header","schema_version":1,"id":"` + id + `","started_at":"` + now.Add(-45*time.Minute).Format(time.RFC3339) + `"}` + "\n" +
					`{"type":"sample","ts":"` + now.Add(-30*time.Minute).Format(time.RFC3339) + `","elapsed_s":900,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":150}}` + "\n"
				if err := os.WriteFile(filepath.Join(store.Dir(), id+".jsonl"), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
				err := state.Save(statePath, state.RuntimeState{
					Version: state.CurrentVersion,
					Fan: state.FanState{
						Running:   true,
						Mode:      "AUTO",
						LastSpeed: 80,
						UpdatedAt: now.Add(-30 * time.Minute),
					},
					ActiveWorkout: &state.ActiveWorkoutState{
						ID:        id,
						StartedAt: now.Add(-45 * time.Minute),
					},
					UpdatedAt: now.Add(-30 * time.Minute),
				})
				if err != nil {
					t.Fatal(err)
				}
			},
			recoveryWindow: 15 * time.Minute,
			wantExists:     true,
			wantRunning:    false,
			wantActiveID:   "",
			wantFinalized:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			workoutsDir := filepath.Join(dir, "workouts")
			statePath := state.DefaultPath(workoutsDir)
			store := workout.NewStore(workoutsDir)

			tc.setup(t, statePath, store)

			got, exists := app.LoadAndNormalizeRuntimeState(statePath, store, tc.recoveryWindow)
			if exists != tc.wantExists {
				t.Fatalf("exists = %v, want %v", exists, tc.wantExists)
			}
			if !exists {
				return
			}
			if got.Fan.Running != tc.wantRunning {
				t.Fatalf("Fan.Running = %v, want %v", got.Fan.Running, tc.wantRunning)
			}
			gotID := ""
			if got.ActiveWorkout != nil {
				gotID = got.ActiveWorkout.ID
			}
			if gotID != tc.wantActiveID {
				t.Fatalf("ActiveWorkout.ID = %q, want %q", gotID, tc.wantActiveID)
			}
			if tc.wantFinalized {
				detail, err := store.Get("2026-12-04T09-00-00Z_stale1")
				if err != nil {
					t.Fatalf("store.Get() error: %v", err)
				}
				if detail.Incomplete {
					t.Fatalf("expected stale workout to be finalized (Incomplete=false)")
				}
			}
		})
	}
}
