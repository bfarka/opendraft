package workout

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func syntheticECGBeat(fs int, bpm float64, totalSec float64, prematureAtBeat int) []float64 {
	total := int(math.Round(totalSec * float64(fs)))
	ecg := make([]float64, total)
	period := 60.0 / bpm
	t := 0.5
	beatIdx := 0
	for t < totalSec-0.3 {
		center := int(math.Round(t * float64(fs)))
		// Sharp QRS complex (~800 uV peak)
		for dt := -3; dt <= 3; dt++ {
			idx := center + dt
			if idx >= 0 && idx < total {
				switch dt {
				case -2:
					ecg[idx] = -120
				case -1:
					ecg[idx] = 250
				case 0:
					ecg[idx] = 850
				case 1:
					ecg[idx] = -350
				case 2:
					ecg[idx] = -100
				}
			}
		}
		beatIdx++
		if prematureAtBeat > 0 && beatIdx == prematureAtBeat {
			t += period * 0.60 // premature beat (extrasystole)
		} else if prematureAtBeat > 0 && beatIdx == prematureAtBeat+1 {
			t += period * 1.40 // compensatory pause
		} else {
			t += period
		}
	}
	return ecg
}

func writeSyntheticECGWorkout(t *testing.T, dir, id string, ecg []float64) {
	t.Helper()
	path := filepath.Join(dir, id+".jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()

	enc := json.NewEncoder(f)
	t0 := time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)
	_ = enc.Encode(Header{
		Type:          RecordHeader,
		SchemaVersion: SchemaVersion,
		ID:            id,
		StartedAt:     t0,
	})
	durSec := len(ecg) / 130
	for s := 0; s < durSec; s++ {
		hr := 120.0
		pw := 150.0
		if s == 10 {
			hr = 152.0
			pw = 310.0
		}
		_ = enc.Encode(Sample{
			Type:        RecordSample,
			Timestamp:   t0.Add(time.Duration(s) * time.Second),
			ElapsedSec:  s,
			Mode:        "AUTO",
			HRConnected: true,
			Metrics: map[string]float64{
				"hr_bpm":          hr,
				"power_w":         pw,
				"fan_applied_pct": 40,
			},
		})
	}
	for off := 0; off < len(ecg); off += 73 {
		end := min(len(ecg), off+73)
		_ = enc.Encode(Series{
			Type:         RecordSeries,
			Timestamp:    t0.Add(time.Duration(float64(off)/130.0) * time.Second),
			Stream:       "ecg",
			SampleRateHz: 130,
			Unit:         "uV",
			Values:       ecg[off:end],
		})
	}
}

func TestGetECGSummaryAndStrip(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	// 25s synthetic 120 bpm ECG with one premature beat at beat 15
	ecg := syntheticECGBeat(130, 120, 25, 15)
	writeSyntheticECGWorkout(t, dir, "2026-12-02T18-00-00Z_ecg01", ecg)

	sum, err := store.GetECGSummary("2026-12-02T18-00-00Z_ecg01")
	if err != nil {
		t.Fatalf("GetECGSummary: %v", err)
	}
	if !sum.HasECG {
		t.Fatalf("expected HasECG=true")
	}
	if sum.SampleRateHz != 130 || sum.TotalSamples != len(ecg) {
		t.Fatalf("unexpected sample metadata: rate=%d total=%d", sum.SampleRateHz, sum.TotalSamples)
	}
	if sum.BeatCount < 40 {
		t.Fatalf("expected >=40 detected beats, got %d", sum.BeatCount)
	}
	if sum.PeakHRBPM != 152 || sum.PeakHRSec != 10 {
		t.Fatalf("unexpected peak HR: %.1f at %.1fs", sum.PeakHRBPM, sum.PeakHRSec)
	}
	if sum.PeakPowerW != 310 || sum.PeakPowerSec != 10 {
		t.Fatalf("unexpected peak power: %.1f at %.1fs", sum.PeakPowerW, sum.PeakPowerSec)
	}
	if len(sum.IrregularBeats) == 0 {
		t.Fatalf("expected at least 1 irregular beat detected")
	}
	if sum.IrregularBeats[0].Kind != "premature_with_pause" {
		t.Fatalf("expected premature_with_pause, got %s", sum.IrregularBeats[0].Kind)
	}

	strip, err := store.GetECGStrip("2026-12-02T18-00-00Z_ecg01", 5, 10)
	if err != nil {
		t.Fatalf("GetECGStrip: %v", err)
	}
	if len(strip.Values) != 1300 {
		t.Fatalf("expected 1300 samples in 10s strip, got %d", len(strip.Values))
	}
	if len(strip.Peaks) < 15 {
		t.Fatalf("expected >=15 peaks in 10s strip, got %d", len(strip.Peaks))
	}
}

func TestGetECGSummary_NoECG(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	writeSyntheticECGWorkout(t, dir, "2026-12-02T18-00-00Z_noecg", nil)

	sum, err := store.GetECGSummary("2026-12-02T18-00-00Z_noecg")
	if err != nil {
		t.Fatalf("GetECGSummary: %v", err)
	}
	if sum.HasECG {
		t.Fatalf("expected HasECG=false")
	}
}
