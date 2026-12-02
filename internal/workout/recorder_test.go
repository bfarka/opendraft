package workout

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
)

func TestRecorderLifecycleAndMinDuration(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	rec := NewRecorder(store)

	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	rec.nowFn = func() time.Time { return now }
	rec.sampleEvery = 0 // drive samples deterministically via RecordSample

	meta := SessionMeta{
		AppVersion: "test",
		HRDevice:   &DeviceMeta{ID: "hr-1", Name: "H10"},
		FanDevice:  &DeviceMeta{ID: "fan-1", Name: "Shelly"},
		Curve:      &CurveMeta{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100, WindowSeconds: 120, Percentile: 80},
	}

	// 1. Short session (< 10s) should be discarded.
	if err := rec.Sync(control.Snapshot{Running: true, Mode: control.ModeAuto, BPM: 125, EffectiveBPM: 125, TargetSpeed: 25, AppliedSpeed: 25, HRConnected: true}, meta); err != nil {
		t.Fatalf("Sync start short: %v", err)
	}
	if _, ok := rec.Active(); !ok {
		t.Fatalf("expected active session after start")
	}
	now = now.Add(5 * time.Second)
	if err := rec.Sync(control.Snapshot{Running: false}, meta); err != nil {
		t.Fatalf("Sync stop short: %v", err)
	}
	if _, ok := rec.Active(); ok {
		t.Fatalf("expected no active session after stop")
	}
	list, err := store.List()
	if err != nil {
		t.Fatalf("List after short: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected short <10s workout to be discarded, got %d", len(list))
	}

	// 2. Normal session (>= 10s) with extra metrics should be persisted with summary.
	now = now.Add(10 * time.Second)
	if err := rec.Sync(control.Snapshot{Running: true, Mode: control.ModeAuto, BPM: 130, EffectiveBPM: 128, TargetSpeed: 30, AppliedSpeed: 30, HRConnected: true}, meta); err != nil {
		t.Fatalf("Sync start: %v", err)
	}
	active, ok := rec.Active()
	if !ok {
		t.Fatalf("expected active session")
	}

	now = now.Add(10 * time.Second)
	metaWithExtra := meta
	metaWithExtra.ExtraMetrics = map[string]float64{"power_w": 240}
	if err := rec.RecordSample(control.Snapshot{Running: true, Mode: control.ModeAuto, BPM: 150, EffectiveBPM: 145, TargetSpeed: 70, AppliedSpeed: 70, HRConnected: true}, metaWithExtra); err != nil {
		t.Fatalf("RecordSample: %v", err)
	}

	now = now.Add(5 * time.Second)
	if err := rec.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	detail, err := store.Get(active.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if detail.Incomplete {
		t.Errorf("expected complete workout after Close()")
	}
	if detail.Summary.DurationSec != 15 {
		t.Errorf("DurationSec = %d, want 15", detail.Summary.DurationSec)
	}
	if detail.Summary.SampleCount != 2 {
		t.Errorf("SampleCount = %d, want 2", detail.Summary.SampleCount)
	}
	if got := detail.Summary.Stats["hr_bpm"].Avg; got != 140 {
		t.Errorf("hr_bpm avg = %v, want 140", got)
	}
	if got := detail.Summary.Stats["power_w"].Max; got != 240 {
		t.Errorf("power_w max = %v, want 240", got)
	}
}

func TestRecorderRecordEKGPacket(t *testing.T) {
	store := NewStore(t.TempDir())
	rec := NewRecorder(store)
	rec.SetMinDuration(0)
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	rec.nowFn = func() time.Time { return now }

	// No-op when inactive
	if err := rec.RecordEKGPacket(domain.EKGPacket{Timestamp: now, SampleRate: 130, SamplesUV: []int32{10, 20}}); err != nil {
		t.Fatalf("inactive RecordEKGPacket: %v", err)
	}

	if err := rec.Sync(control.Snapshot{Running: true, Mode: control.ModeAuto, BPM: 120}, SessionMeta{}); err != nil {
		t.Fatalf("start Sync: %v", err)
	}
	active, ok := rec.Active()
	if !ok {
		t.Fatalf("expected active session")
	}

	if err := rec.RecordEKGPacket(domain.EKGPacket{
		Timestamp:  now.Add(time.Second),
		SampleRate: 130,
		SamplesUV:  []int32{100, -250, 950},
	}); err != nil {
		t.Fatalf("RecordEKGPacket: %v", err)
	}

	now = now.Add(2 * time.Second)
	if err := rec.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	path, err := store.filePath(active.ID)
	if err != nil {
		t.Fatalf("filePath: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, `"type":"series"`) || !strings.Contains(content, `"stream":"ecg"`) || !strings.Contains(content, `[100,-250,950]`) {
		t.Fatalf("expected ECG series line in workout JSONL, got:\n%s", content)
	}
}
