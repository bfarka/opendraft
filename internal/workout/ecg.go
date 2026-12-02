package workout

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
)

// IrregularBeat describes a candidate premature beat / R-R interval outlier.
type IrregularBeat struct {
	ElapsedSec    float64 `json:"elapsed_s"`
	RRMs          float64 `json:"rr_ms"`
	LocalMedianMs float64 `json:"local_median_ms"`
	NextRRMs      float64 `json:"next_rr_ms,omitempty"`
	Ratio         float64 `json:"ratio"`
	Kind          string  `json:"kind"` // "premature" or "premature_with_pause"
}

// HRVPoint holds 30-second bucketed HRV metrics over the workout.
type HRVPoint struct {
	ElapsedSec float64 `json:"elapsed_s"`
	RMSSDMs    float64 `json:"rmssd_ms"`
	MeanRRMs   float64 `json:"mean_rr_ms"`
}

// ECGSummary contains R-peak, HRV, peak intensity, and rhythm outlier analysis for a workout.
type ECGSummary struct {
	HasECG         bool            `json:"has_ecg"`
	SampleRateHz   int             `json:"sample_rate_hz"`
	TotalSamples   int             `json:"total_samples"`
	DurationSec    float64         `json:"duration_s"`
	BeatCount      int             `json:"beat_count"`
	MedianRRMs     float64         `json:"median_rr_ms"`
	RMSSDMs        float64         `json:"rmssd_ms"`
	SDNNMs         float64         `json:"sdnn_ms"`
	PNN50Pct       float64         `json:"pnn50_pct"`
	PeakHRSec      float64         `json:"peak_hr_s"`
	PeakHRBPM      float64         `json:"peak_hr_bpm"`
	PeakPowerSec   float64         `json:"peak_power_s"`
	PeakPowerW     float64         `json:"peak_power_w"`
	IrregularBeats []IrregularBeat `json:"irregular_beats"`
	HRVTimeline    []HRVPoint      `json:"hrv_timeline"`
}

// ECGPeak marks a detected R-peak inside an ECG strip.
type ECGPeak struct {
	OffsetSec  float64 `json:"offset_s"`
	SampleIdx  int     `json:"sample_idx"`
	RRMs       float64 `json:"rr_ms,omitempty"`
	InstantBPM float64 `json:"instant_bpm,omitempty"`
	Irregular  bool    `json:"irregular,omitempty"`
}

// ECGStrip holds a focused window of 130 Hz ECG samples and detected R-peaks.
type ECGStrip struct {
	StartSec     float64   `json:"start_s"`
	DurationSec  float64   `json:"duration_s"`
	TotalDurSec  float64   `json:"total_duration_s"`
	SampleRateHz int       `json:"sample_rate_hz"`
	Values       []float64 `json:"values"`
	Peaks        []ECGPeak `json:"peaks"`
}

type parsedECGData struct {
	fs           int
	ecg          []float64
	peakHRSec    float64
	peakHRBPM    float64
	peakPowerSec float64
	peakPowerW   float64
}

func (s *Store) loadECGData(id string) (*parsedECGData, error) {
	path, err := s.filePath(id)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("open workout %q: %w", id, err)
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	out := &parsedECGData{fs: 130}
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var probe struct {
			Type RecordType `json:"type"`
		}
		if err := json.Unmarshal(line, &probe); err != nil {
			continue
		}
		switch probe.Type {
		case RecordSample:
			var sm Sample
			if err := json.Unmarshal(line, &sm); err != nil {
				continue
			}
			if hr := sm.Metrics["hr_bpm"]; hr > out.peakHRBPM {
				out.peakHRBPM = hr
				out.peakHRSec = float64(sm.ElapsedSec)
			}
			if pw := sm.Metrics["power_w"]; pw > out.peakPowerW {
				out.peakPowerW = pw
				out.peakPowerSec = float64(sm.ElapsedSec)
			}
		case RecordSeries:
			var sr Series
			if err := json.Unmarshal(line, &sr); err != nil {
				continue
			}
			if sr.Stream == "ecg" && len(sr.Values) > 0 {
				if sr.SampleRateHz > 0 {
					out.fs = sr.SampleRateHz
				}
				out.ecg = append(out.ecg, sr.Values...)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan workout %q: %w", id, err)
	}
	return out, nil
}

// GetECGSummary analyzes the workout's 130 Hz ECG stream for R-peaks, HRV, and irregular beats.
func (s *Store) GetECGSummary(id string) (*ECGSummary, error) {
	data, err := s.loadECGData(id)
	if err != nil {
		return nil, err
	}
	if len(data.ecg) == 0 {
		return &ECGSummary{
			HasECG:         false,
			IrregularBeats: []IrregularBeat{},
			HRVTimeline:    []HRVPoint{},
		}, nil
	}

	fs := data.fs
	peaks := detectRPeaks(data.ecg, fs)
	durSec := float64(len(data.ecg)) / float64(fs)

	summary := &ECGSummary{
		HasECG:         true,
		SampleRateHz:   fs,
		TotalSamples:   len(data.ecg),
		DurationSec:    durSec,
		BeatCount:      len(peaks),
		PeakHRSec:      data.peakHRSec,
		PeakHRBPM:      data.peakHRBPM,
		PeakPowerSec:   data.peakPowerSec,
		PeakPowerW:     data.peakPowerW,
		IrregularBeats: []IrregularBeat{},
		HRVTimeline:    []HRVPoint{},
	}

	if len(peaks) < 2 {
		return summary, nil
	}

	rrMs := make([]float64, len(peaks)-1)
	for i := 0; i < len(peaks)-1; i++ {
		rrMs[i] = float64(peaks[i+1]-peaks[i]) * 1000.0 / float64(fs)
	}

	summary.MedianRRMs = medianFloat64(rrMs)
	summary.SDNNMs = stddevFloat64(rrMs)
	summary.RMSSDMs, summary.PNN50Pct = computeRMSSDAndPNN50(rrMs)
	summary.IrregularBeats = detectIrregularBeats(peaks, rrMs, fs, 25)
	summary.HRVTimeline = computeHRVTimeline(peaks, rrMs, fs, 30.0)
	return summary, nil
}

// GetECGStrip extracts a focused ECG waveform window with R-peak and R-R annotations.
func (s *Store) GetECGStrip(id string, startSec, durationSec float64) (*ECGStrip, error) {
	data, err := s.loadECGData(id)
	if err != nil {
		return nil, err
	}
	if len(data.ecg) == 0 {
		return nil, ErrNotFound
	}

	if durationSec <= 0 {
		durationSec = 10
	}
	durationSec = math.Max(2, math.Min(30, durationSec))

	fs := data.fs
	totalDur := float64(len(data.ecg)) / float64(fs)
	maxStart := math.Max(0, totalDur-durationSec)
	startSec = math.Max(0, math.Min(maxStart, startSec))

	startIdx := int(math.Round(startSec * float64(fs)))
	endIdx := startIdx + int(math.Round(durationSec*float64(fs)))
	if endIdx > len(data.ecg) {
		endIdx = len(data.ecg)
	}
	if startIdx >= endIdx {
		startIdx = max(0, endIdx-fs*2)
	}

	// Pad 2 seconds on each side for accurate edge R-peak & R-R calculation.
	padSamples := 2 * fs
	ctxStart := max(0, startIdx-padSamples)
	ctxEnd := min(len(data.ecg), endIdx+padSamples)
	ctxPeaks := detectRPeaks(data.ecg[ctxStart:ctxEnd], fs)

	ctxRR := make([]float64, max(0, len(ctxPeaks)-1))
	for i := 0; i < len(ctxPeaks)-1; i++ {
		ctxRR[i] = float64(ctxPeaks[i+1]-ctxPeaks[i]) * 1000.0 / float64(fs)
	}

	var stripPeaks []ECGPeak
	for i, relIdx := range ctxPeaks {
		absIdx := ctxStart + relIdx
		if absIdx < startIdx || absIdx >= endIdx {
			continue
		}
		var rr float64
		var bpm float64
		var irregular bool
		if i > 0 {
			rr = ctxRR[i-1]
			if rr > 0 {
				bpm = 60000.0 / rr
			}
			if i >= 4 {
				lo := max(0, i-6)
				med := medianFloat64(ctxRR[lo : i-1])
				if med >= 350 && med <= 1500 && rr >= 280 && rr < 0.78*med {
					irregular = true
				}
			}
		}
		stripPeaks = append(stripPeaks, ECGPeak{
			OffsetSec:  float64(absIdx-startIdx) / float64(fs),
			SampleIdx:  absIdx - startIdx,
			RRMs:       math.Round(rr*10) / 10,
			InstantBPM: math.Round(bpm*10) / 10,
			Irregular:  irregular,
		})
	}
	if stripPeaks == nil {
		stripPeaks = []ECGPeak{}
	}

	vals := make([]float64, endIdx-startIdx)
	copy(vals, data.ecg[startIdx:endIdx])

	return &ECGStrip{
		StartSec:     float64(startIdx) / float64(fs),
		DurationSec:  float64(endIdx-startIdx) / float64(fs),
		TotalDurSec:  totalDur,
		SampleRateHz: fs,
		Values:       vals,
		Peaks:        stripPeaks,
	}, nil
}

// detectRPeaks finds QRS R-peak sample indices using baseline removal, squared
// derivative energy, and an adaptive chunked threshold with a 280 ms refractory period.
func detectRPeaks(ecg []float64, fs int) []int {
	n := len(ecg)
	if n < 5 || fs <= 0 {
		return nil
	}

	// 1. Remove baseline wander (~192 ms moving average).
	maWin := max(3, int(math.Round(0.192*float64(fs))))
	hp := make([]float64, n)
	var sum float64
	for i := 0; i < n; i++ {
		sum += ecg[i]
		if i >= maWin {
			sum -= ecg[i-maWin]
			hp[i] = ecg[i] - sum/float64(maWin)
		} else {
			hp[i] = ecg[i] - sum/float64(i+1)
		}
	}

	// 2. Squared derivative energy smoothed over ~85 ms.
	smWin := max(3, int(math.Round(0.085*float64(fs))))
	sm := make([]float64, n)
	energyBuf := make([]float64, smWin)
	var eSum float64
	for i := 1; i < n; i++ {
		d := hp[i] - hp[i-1]
		e := d * d
		slot := i % smWin
		if i >= smWin {
			eSum -= energyBuf[slot]
		}
		energyBuf[slot] = e
		eSum += e
		denom := min(i+1, smWin)
		sm[i] = eSum / float64(denom)
	}

	// 3. Adaptive chunked peak detection with 280 ms refractory period.
	refrac := max(1, int(math.Round(0.28*float64(fs))))
	refine := max(2, int(math.Round(0.06*float64(fs))))
	chunk := 5 * fs
	var peaks []int
	lastPeak := -refrac

	for i := 0; i < n; i += chunk {
		end := min(n, i+chunk)
		var chunkMax float64
		for k := i; k < end; k++ {
			if sm[k] > chunkMax {
				chunkMax = sm[k]
			}
		}
		thresh := math.Max(5000.0, 0.30*chunkMax)
		for j := max(1, i); j < end-1; j++ {
			if j-lastPeak < refrac {
				continue
			}
			if sm[j] > thresh && sm[j] >= sm[j-1] && sm[j] >= sm[j+1] {
				lo := max(0, j-refine)
				hi := min(n, j+refine+1)
				best := j
				bestAbs := math.Abs(hp[j])
				for k := lo; k < hi; k++ {
					if a := math.Abs(hp[k]); a > bestAbs {
						bestAbs = a
						best = k
					}
				}
				if len(peaks) == 0 || best-peaks[len(peaks)-1] >= refrac {
					peaks = append(peaks, best)
					lastPeak = best
				}
			}
		}
	}
	return peaks
}

func detectIrregularBeats(peaks []int, rrMs []float64, fs, maxEvents int) []IrregularBeat {
	if len(rrMs) < 8 {
		return []IrregularBeat{}
	}
	var events []IrregularBeat
	for k := 5; k < len(rrMs); k++ {
		lo := max(0, k-7)
		med := medianFloat64(rrMs[lo:k])
		rr := rrMs[k]
		if med < 350 || med > 1500 || rr < 280 {
			continue
		}
		ratio := rr / med
		if ratio < 0.78 {
			var nextRR float64
			kind := "premature"
			if k+1 < len(rrMs) {
				nextRR = rrMs[k+1]
				if nextRR > 1.25*med {
					kind = "premature_with_pause"
				}
			}
			events = append(events, IrregularBeat{
				ElapsedSec:    math.Round(float64(peaks[k+1])/float64(fs)*10) / 10,
				RRMs:          math.Round(rr*10) / 10,
				LocalMedianMs: math.Round(med*10) / 10,
				NextRRMs:      math.Round(nextRR*10) / 10,
				Ratio:         math.Round(ratio*1000) / 1000,
				Kind:          kind,
			})
		}
	}
	if len(events) > maxEvents {
		sort.Slice(events, func(i, j int) bool {
			return events[i].Ratio < events[j].Ratio
		})
		events = events[:maxEvents]
		sort.Slice(events, func(i, j int) bool {
			return events[i].ElapsedSec < events[j].ElapsedSec
		})
	}
	return events
}

func computeHRVTimeline(peaks []int, rrMs []float64, fs int, bucketSec float64) []HRVPoint {
	if len(rrMs) < 2 {
		return []HRVPoint{}
	}
	var timeline []HRVPoint
	curBucket := 0
	var bucketRRs []float64
	flush := func(b int, rrs []float64) {
		if len(rrs) < 3 {
			return
		}
		rmssd, _ := computeRMSSDAndPNN50(rrs)
		var sum float64
		for _, v := range rrs {
			sum += v
		}
		timeline = append(timeline, HRVPoint{
			ElapsedSec: (float64(b) + 0.5) * bucketSec,
			RMSSDMs:    math.Round(rmssd*10) / 10,
			MeanRRMs:   math.Round((sum/float64(len(rrs)))*10) / 10,
		})
	}
	for i, rr := range rrMs {
		t := float64(peaks[i+1]) / float64(fs)
		b := int(t / bucketSec)
		if b != curBucket {
			flush(curBucket, bucketRRs)
			bucketRRs = bucketRRs[:0]
			curBucket = b
		}
		if rr >= 280 && rr <= 2000 {
			bucketRRs = append(bucketRRs, rr)
		}
	}
	flush(curBucket, bucketRRs)
	return timeline
}

func computeRMSSDAndPNN50(rrMs []float64) (rmssd, pnn50 float64) {
	if len(rrMs) < 2 {
		return 0, 0
	}
	var sumSq float64
	var nn50, valid int
	for i := 1; i < len(rrMs); i++ {
		if rrMs[i] < 280 || rrMs[i] > 2000 || rrMs[i-1] < 280 || rrMs[i-1] > 2000 {
			continue
		}
		diff := rrMs[i] - rrMs[i-1]
		sumSq += diff * diff
		if math.Abs(diff) > 50 {
			nn50++
		}
		valid++
	}
	if valid == 0 {
		return 0, 0
	}
	return math.Round(math.Sqrt(sumSq/float64(valid))*10) / 10, math.Round(float64(nn50)/float64(valid)*1000) / 10
}

func medianFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]float64, len(vals))
	copy(cp, vals)
	sort.Float64s(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 0 {
		return (cp[mid-1] + cp[mid]) / 2
	}
	return cp[mid]
}

func stddevFloat64(vals []float64) float64 {
	if len(vals) < 2 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / float64(len(vals))
	var sq float64
	for _, v := range vals {
		d := v - mean
		sq += d * d
	}
	return math.Round(math.Sqrt(sq/float64(len(vals)))*10) / 10
}
