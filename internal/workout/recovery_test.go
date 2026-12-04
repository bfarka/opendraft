package workout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/control"
)

func TestRecorderDetachPreservesShortFileWithoutSummary(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	rec := NewRecorder(store)
	rec.sampleEvery = 0
	rec.nowFn = func() time.Time { return now }
	rec.SetMinDuration(10 * time.Second)

	snap := control.Snapshot{Running: true, Mode: control.ModeAuto, BPM: 140, TargetSpeed: 60, AppliedSpeed: 60}
	if err := rec.Sync(snap, SessionMeta{}); err != nil {
		t.Fatalf("Sync start error: %v", err)
	}
	active, ok := rec.Active()
	if !ok {
		t.Fatalf("expected active session after Sync")
	}

	// Only 2 seconds elapsed (< 10s minDuration).
	now = now.Add(2 * time.Second)
	if err := rec.Detach(); err != nil {
		t.Fatalf("Detach() error: %v", err)
	}
	if _, ok := rec.Active(); ok {
		t.Fatalf("expected inactive recorder after Detach")
	}

	detail, err := store.Get(active.ID)
	if err != nil {
		t.Fatalf("store.Get(%q) error: %v (short file should not be deleted on Detach)", active.ID, err)
	}
	if !detail.Incomplete {
		t.Fatalf("expected Incomplete=true after Detach")
	}
	if len(detail.Samples) != 1 {
		t.Fatalf("expected 1 sample, got %d", len(detail.Samples))
	}
}

func TestRecorderResumeAndFinalizeIncomplete(t *testing.T) {
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		setup          func(t *testing.T, store *Store, id string)
		resumeNow      time.Time
		maxGap         time.Duration
		wantResumed    bool
		wantErr        bool
		wantElapsedMin int
		wantSamples    int
		wantIncomplete bool
	}{
		{
			name: "happy path resume within window",
			setup: func(t *testing.T, store *Store, id string) {
				writeWorkoutLines(t, store, id, []string{
					`{"type":"header","schema_version":1,"id":"` + id + `","started_at":"2026-12-04T10:00:00Z"}`,
					`{"type":"sample","ts":"2026-12-04T10:00:05Z","elapsed_s":5,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":140,"fan_target_pct":60}}`,
				})
			},
			resumeNow:      base.Add(2 * time.Minute),
			maxGap:         15 * time.Minute,
			wantResumed:    true,
			wantElapsedMin: 120,
			wantSamples:    2, // 1 existing + 1 new sample after resume
			wantIncomplete: false,
		},
		{
			name: "crash-truncated partial trailing line is stripped before resume",
			setup: func(t *testing.T, store *Store, id string) {
				writeWorkoutLinesRaw(t, store, id,
					`{"type":"header","schema_version":1,"id":"`+id+`","started_at":"2026-12-04T10:00:00Z"}`+"\n"+
						`{"type":"sample","ts":"2026-12-04T10:00:10Z","elapsed_s":10,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":150,"fan_target_pct":70}}`+"\n"+
						`{"type":"sample","ts":"2026-12-04T10:00:11Z","broken`,
				)
			},
			resumeNow:      base.Add(30 * time.Second),
			maxGap:         15 * time.Minute,
			wantResumed:    true,
			wantElapsedMin: 30,
			wantSamples:    2,
			wantIncomplete: false,
		},
		{
			name: "already finalized workout is not resumed",
			setup: func(t *testing.T, store *Store, id string) {
				writeWorkoutLines(t, store, id, []string{
					`{"type":"header","schema_version":1,"id":"` + id + `","started_at":"2026-12-04T10:00:00Z"}`,
					`{"type":"sample","ts":"2026-12-04T10:00:15Z","elapsed_s":15,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":145}}`,
					`{"type":"summary","ended_at":"2026-12-04T10:00:15Z","duration_s":15,"sample_count":1,"stats":{}}`,
				})
			},
			resumeNow:   base.Add(1 * time.Minute),
			maxGap:      15 * time.Minute,
			wantResumed: false,
		},
		{
			name: "stale workout beyond maxGap is finalized as incomplete",
			setup: func(t *testing.T, store *Store, id string) {
				writeWorkoutLines(t, store, id, []string{
					`{"type":"header","schema_version":1,"id":"` + id + `","started_at":"2026-12-04T10:00:00Z"}`,
					`{"type":"sample","ts":"2026-12-04T10:01:00Z","elapsed_s":60,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":155}}`,
				})
			},
			resumeNow:      base.Add(20 * time.Minute),
			maxGap:         15 * time.Minute,
			wantResumed:    false,
			wantSamples:    1,
			wantIncomplete: false, // finalized by FinalizeIncomplete
		},
		{
			name: "clock jump backward does not mark stale and clamps elapsed >= maxElapsed",
			setup: func(t *testing.T, store *Store, id string) {
				writeWorkoutLines(t, store, id, []string{
					`{"type":"header","schema_version":1,"id":"` + id + `","started_at":"2026-12-04T10:00:00Z"}`,
					`{"type":"sample","ts":"2026-12-04T10:05:00Z","elapsed_s":300,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":160}}`,
				})
			},
			resumeNow:      base.Add(2 * time.Minute), // earlier than lastTS (10:05)
			maxGap:         15 * time.Minute,
			wantResumed:    true,
			wantElapsedMin: 300, // clamped >= maxElapsed
			wantSamples:    2,
			wantIncomplete: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := NewStore(t.TempDir())
			id := "2026-12-04T10-00-00Z_test01"
			tc.setup(t, store, id)

			now := tc.resumeNow
			rec := NewRecorder(store)
			rec.sampleEvery = 0
			rec.SetMinDuration(0)
			rec.nowFn = func() time.Time { return now }

			snap := control.Snapshot{Running: true, Mode: control.ModeAuto, BPM: 152, TargetSpeed: 75, AppliedSpeed: 75}
			resumed, err := rec.Resume(id, snap, SessionMeta{}, tc.maxGap)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Resume() error = %v, wantErr %v", err, tc.wantErr)
			}
			if resumed != tc.wantResumed {
				t.Fatalf("Resume() = %v, want %v", resumed, tc.wantResumed)
			}

			if tc.wantResumed {
				active, ok := rec.Active()
				if !ok {
					t.Fatalf("expected active session after Resume")
				}
				if active.ElapsedSec < tc.wantElapsedMin {
					t.Fatalf("Active().ElapsedSec = %d, want >= %d", active.ElapsedSec, tc.wantElapsedMin)
				}
				now = now.Add(1 * time.Second)
				if err := rec.RecordSample(snap, SessionMeta{}); err != nil {
					t.Fatalf("RecordSample() error: %v", err)
				}
				if err := rec.Close(); err != nil {
					t.Fatalf("Close() error: %v", err)
				}
			}

			if tc.wantSamples > 0 {
				detail, err := store.Get(id)
				if err != nil {
					t.Fatalf("store.Get(%q) error: %v", id, err)
				}
				if len(detail.Samples) != tc.wantSamples {
					t.Fatalf("len(Samples) = %d, want %d", len(detail.Samples), tc.wantSamples)
				}
				if detail.Incomplete != tc.wantIncomplete {
					t.Fatalf("Incomplete = %v, want %v", detail.Incomplete, tc.wantIncomplete)
				}
			}
		})
	}
}

func TestStoreFinalizeIncompleteIdempotent(t *testing.T) {
	store := NewStore(t.TempDir())
	id := "2026-12-04T10-00-00Z_idem01"
	writeWorkoutLines(t, store, id, []string{
		`{"type":"header","schema_version":1,"id":"` + id + `","started_at":"2026-12-04T10:00:00Z"}`,
		`{"type":"sample","ts":"2026-12-04T10:00:30Z","elapsed_s":30,"mode":"MANUAL","hr_connected":false,"metrics":{"fan_target_pct":50}}`,
	})

	endedAt := time.Date(2026, 12, 4, 10, 0, 30, 0, time.UTC)
	if err := store.FinalizeIncomplete(id, endedAt); err != nil {
		t.Fatalf("first FinalizeIncomplete() error: %v", err)
	}
	if err := store.FinalizeIncomplete(id, endedAt.Add(time.Minute)); err != nil {
		t.Fatalf("second FinalizeIncomplete() error: %v", err)
	}

	detail, err := store.Get(id)
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if detail.Incomplete {
		t.Fatalf("expected Incomplete=false")
	}
	if detail.Summary.DurationSec != 30 || detail.Summary.SampleCount != 1 {
		t.Fatalf("unexpected summary: %+v", detail.Summary)
	}
}

func writeWorkoutLines(t *testing.T, store *Store, id string, lines []string) {
	t.Helper()
	writeWorkoutLinesRaw(t, store, id, strings.Join(lines, "\n")+"\n")
}

func writeWorkoutLinesRaw(t *testing.T, store *Store, id string, content string) {
	t.Helper()
	if err := os.MkdirAll(store.Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Dir(), id+".jsonl")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
