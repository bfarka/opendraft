package workout

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateID(t *testing.T) {
	tests := []struct {
		id      string
		wantErr bool
	}{
		{"2026-12-02T12-00-00Z_abc123", false},
		{"workout_1", false},
		{"", true},
		{"../secret", true},
		{"a/b", true},
		{"a.jsonl", true},
		{strings.Repeat("a", 129), true},
	}

	for _, tc := range tests {
		err := ValidateID(tc.id)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateID(%q) error = %v, wantErr=%v", tc.id, err, tc.wantErr)
		}
	}
}

func TestStoreListGetDeleteAndCrashRecovery(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	// Empty directory should return empty slice without error.
	list, err := store.List()
	if err != nil {
		t.Fatalf("List empty: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected 0 workouts, got %d", len(list))
	}

	// Write an incomplete workout (no summary line, simulating sudden power loss).
	incompleteID := "2026-12-01T10-00-00Z_111111"
	incompleteContent := strings.Join([]string{
		`{"type":"header","schema_version":1,"id":"` + incompleteID + `","started_at":"2026-12-01T10:00:00Z","hr_device":{"id":"hr1","name":"Polar H10"}}`,
		`{"type":"sample","ts":"2026-12-01T10:00:00Z","elapsed_s":0,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":120,"effective_bpm":120,"fan_target_pct":20,"fan_applied_pct":20,"power_w":180}}`,
		`{"type":"sample","ts":"2026-12-01T10:00:10Z","elapsed_s":10,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":140,"effective_bpm":135,"fan_target_pct":60,"fan_applied_pct":60,"power_w":220}}`,
		`{"type":"series","ts":"2026-12-01T10:00:10Z","stream":"ecg_uv","sample_rate_hz":130,"values":[10,20,30]}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, incompleteID+".jsonl"), []byte(incompleteContent), 0o644); err != nil {
		t.Fatalf("write incomplete file: %v", err)
	}

	// Write a newer complete workout.
	completeID := "2026-12-02T11-00-00Z_222222"
	completeContent := strings.Join([]string{
		`{"type":"header","schema_version":1,"id":"` + completeID + `","started_at":"2026-12-02T11:00:00Z"}`,
		`{"type":"sample","ts":"2026-12-02T11:00:00Z","elapsed_s":0,"mode":"MANUAL","hr_connected":false,"metrics":{"hr_bpm":0,"effective_bpm":0,"fan_target_pct":50,"fan_applied_pct":50}}`,
		`{"type":"summary","ended_at":"2026-12-02T11:01:00Z","duration_s":60,"sample_count":1,"stats":{"fan_applied_pct":{"min":50,"max":50,"avg":50,"count":1}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, completeID+".jsonl"), []byte(completeContent), 0o644); err != nil {
		t.Fatalf("write complete file: %v", err)
	}

	list, err = store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 workouts, got %d", len(list))
	}
	// Newest first.
	if list[0].ID != completeID || list[1].ID != incompleteID {
		t.Fatalf("unexpected order: %+v", list)
	}
	if list[0].Incomplete {
		t.Errorf("expected complete workout to have Incomplete=false")
	}
	if !list[1].Incomplete {
		t.Errorf("expected incomplete workout to have Incomplete=true")
	}
	if list[1].DurationSec != 10 {
		t.Errorf("expected recovered duration 10s, got %d", list[1].DurationSec)
	}
	if got := list[1].Stats["power_w"].Avg; got != 200 {
		t.Errorf("expected recovered power_w avg 200, got %v", got)
	}

	// Get detail for incomplete workout and export CSV.
	detail, err := store.Get(incompleteID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(detail.Samples) != 2 {
		t.Fatalf("expected 2 samples, got %d", len(detail.Samples))
	}

	var csvBuf bytes.Buffer
	if err := WriteCSV(&csvBuf, detail); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	csvLines := strings.Split(strings.TrimSpace(csvBuf.String()), "\n")
	if len(csvLines) != 3 {
		t.Fatalf("expected 3 CSV lines, got %d:\n%s", len(csvLines), csvBuf.String())
	}
	wantHeader := "timestamp,elapsed_s,mode,hr_connected,hr_bpm,effective_bpm,fan_target_pct,fan_applied_pct,power_w"
	if csvLines[0] != wantHeader {
		t.Errorf("CSV header = %q, want %q", csvLines[0], wantHeader)
	}

	// Delete workout and verify ErrNotFound.
	if err := store.Delete(incompleteID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(incompleteID); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound after delete, got %v", err)
	}
	if _, err := store.Get("../bad"); !errors.Is(err, ErrInvalidID) {
		t.Errorf("expected ErrInvalidID for traversal, got %v", err)
	}
	if err := store.Delete(incompleteID); !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound deleting missing workout, got %v", err)
	}
	_ = time.Second
}
