package state

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDefaultPath(t *testing.T) {
	tests := []struct {
		name        string
		workoutsDir string
		want        string
	}{
		{
			name:        "standard path",
			workoutsDir: filepath.Join("/home", "user", ".local", "share", "opendraft", "workouts"),
			want:        filepath.Join("/home", "user", ".local", "share", "opendraft", "state.json"),
		},
		{
			name:        "trailing slash cleaned",
			workoutsDir: filepath.Join("/tmp", "opendraft", "workouts") + string(filepath.Separator),
			want:        filepath.Join("/tmp", "opendraft", "state.json"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DefaultPath(tc.workoutsDir); got != tc.want {
				t.Errorf("DefaultPath(%q) = %q, want %q", tc.workoutsDir, got, tc.want)
			}
		})
	}
}

func TestLoadAndSave(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC)

	tests := []struct {
		name       string
		setup      func(t *testing.T, path string)
		wantExists bool
		wantErr    bool
		wantState  RuntimeState
	}{
		{
			name:       "missing file returns exists=false",
			setup:      func(t *testing.T, path string) {},
			wantExists: false,
			wantState:  RuntimeState{Version: CurrentVersion},
		},
		{
			name: "corrupt json returns error",
			setup: func(t *testing.T, path string) {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantExists: false,
			wantErr:    true,
		},
		{
			name: "round-trip running state with active workout",
			setup: func(t *testing.T, path string) {
				st := RuntimeState{
					Version: CurrentVersion,
					Fan: FanState{
						Running:     true,
						Mode:        "AUTO",
						ManualSpeed: 40,
						LastSpeed:   65,
						UpdatedAt:   now,
					},
					ActiveWorkout: &ActiveWorkoutState{
						ID:        "2026-12-04T10-15-00Z_abc123",
						StartedAt: now.Add(-15 * time.Minute),
					},
					UpdatedAt: now,
				}
				if err := Save(path, st); err != nil {
					t.Fatalf("Save() error: %v", err)
				}
			},
			wantExists: true,
			wantState: RuntimeState{
				Version: CurrentVersion,
				Fan: FanState{
					Running:     true,
					Mode:        "AUTO",
					ManualSpeed: 40,
					LastSpeed:   65,
					UpdatedAt:   now,
				},
				ActiveWorkout: &ActiveWorkoutState{
					ID:        "2026-12-04T10-15-00Z_abc123",
					StartedAt: now.Add(-15 * time.Minute),
				},
				UpdatedAt: now,
			},
		},
		{
			name: "round-trip stopped state without active workout",
			setup: func(t *testing.T, path string) {
				st := RuntimeState{
					Fan: FanState{
						Running:     false,
						Mode:        "MANUAL",
						ManualSpeed: 55,
						LastSpeed:   0,
						UpdatedAt:   now,
					},
					UpdatedAt: now,
				}
				if err := Save(path, st); err != nil {
					t.Fatalf("Save() error: %v", err)
				}
			},
			wantExists: true,
			wantState: RuntimeState{
				Version: CurrentVersion,
				Fan: FanState{
					Running:     false,
					Mode:        "MANUAL",
					ManualSpeed: 55,
					LastSpeed:   0,
					UpdatedAt:   now,
				},
				UpdatedAt: now,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "nested", "state.json")
			tc.setup(t, path)

			got, exists, err := Load(path)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tc.wantErr)
			}
			if exists != tc.wantExists {
				t.Fatalf("Load() exists = %v, want %v", exists, tc.wantExists)
			}
			if !tc.wantErr && !reflect.DeepEqual(got, tc.wantState) {
				t.Fatalf("Load() = %+v, want %+v", got, tc.wantState)
			}
		})
	}
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := Save(path, RuntimeState{
		Fan: FanState{Running: true, Mode: "AUTO"},
	}); err != nil {
		t.Fatalf("Save() error: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("expected only state.json in dir, got %v", entries)
	}
}
