package workout

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
)

// DefaultMinDuration is the minimum workout length kept when a session stops.
// Shorter sessions (e.g. quick fan tests) are discarded automatically.
const DefaultMinDuration = 10 * time.Second

// ActiveSession describes a workout currently being recorded.
type ActiveSession struct {
	ID         string
	StartedAt  time.Time
	ElapsedSec int
}

// Recorder streams 1 Hz workout samples to a JSONL file while fan control is running.
type Recorder struct {
	store       *Store
	minDuration time.Duration
	sampleEvery time.Duration
	nowFn       func() time.Time
	stateFn     func() (control.Snapshot, SessionMeta)

	mu         sync.Mutex
	active     bool
	id         string
	filePath   string
	file       *os.File
	writer     *bufio.Writer
	startedAt  time.Time
	samples    int
	maxElapsed int
	acc        *statsAccumulator
	stopTick   chan struct{}
	tickDone   chan struct{}
}

// NewRecorder creates a Recorder writing to store.
func NewRecorder(store *Store) *Recorder {
	return &Recorder{
		store:       store,
		minDuration: DefaultMinDuration,
		sampleEvery: time.Second,
		nowFn:       time.Now,
	}
}

// SetMinDuration overrides the minimum duration threshold (used in tests).
func (r *Recorder) SetMinDuration(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.minDuration = d
}

// SetStateProvider registers a callback polled every second while recording.
func (r *Recorder) SetStateProvider(fn func() (control.Snapshot, SessionMeta)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stateFn = fn
}

// Active returns info about the currently recording workout, if any.
func (r *Recorder) Active() (ActiveSession, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active {
		return ActiveSession{}, false
	}
	elapsed := int(r.nowFn().Sub(r.startedAt).Seconds())
	if elapsed < r.maxElapsed {
		elapsed = r.maxElapsed
	}
	if elapsed < 0 {
		elapsed = 0
	}
	return ActiveSession{
		ID:         r.id,
		StartedAt:  r.startedAt,
		ElapsedSec: elapsed,
	}, true
}

// Sync transitions recording state based on snap.Running (starts on false->true, finishes on true->false).
func (r *Recorder) Sync(snap control.Snapshot, meta SessionMeta) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if snap.Running && !r.active {
		return r.startLocked(snap, meta)
	}
	if !snap.Running && r.active {
		return r.stopLocked()
	}
	return nil
}

// RecordSample appends a single sample when a session is active (primarily for deterministic tests).
func (r *Recorder) RecordSample(snap control.Snapshot, meta SessionMeta) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active {
		return nil
	}
	return r.writeSampleLocked(snap, meta)
}

// RecordSeries appends a high-frequency waveform series record (e.g. Polar H10 130 Hz ECG)
// to the active workout JSONL file. It is a no-op if no workout is currently active.
func (r *Recorder) RecordSeries(s Series) error {
	if len(s.Values) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active || r.writer == nil {
		return nil
	}
	s.Type = RecordSeries
	if s.Timestamp.IsZero() {
		s.Timestamp = r.nowFn().UTC()
	} else {
		s.Timestamp = s.Timestamp.UTC()
	}
	if err := writeJSONLine(r.writer, s); err != nil {
		return fmt.Errorf("write workout series: %w", err)
	}
	if err := r.writer.Flush(); err != nil {
		return fmt.Errorf("flush workout series: %w", err)
	}
	return nil
}

// RecordEKGPacket converts a domain.EKGPacket into a Series record and appends it
// to the active workout JSONL file.
func (r *Recorder) RecordEKGPacket(pkt domain.EKGPacket) error {
	if len(pkt.SamplesUV) == 0 {
		return nil
	}
	vals := make([]float64, len(pkt.SamplesUV))
	for i, uv := range pkt.SamplesUV {
		vals[i] = float64(uv)
	}
	rate := pkt.SampleRate
	if rate <= 0 {
		rate = 130
	}
	return r.RecordSeries(Series{
		Timestamp:    pkt.Timestamp,
		Stream:       "ecg",
		SampleRateHz: rate,
		Unit:         "uV",
		Values:       vals,
	})
}

// Close cleanly finishes any active workout on shutdown.
func (r *Recorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.active {
		return nil
	}
	return r.stopLocked()
}

// Detach stops the recording tick loop, flushes buffered samples, and closes the file
// without writing a Summary record or deleting short files, leaving the workout resumable.
func (r *Recorder) Detach() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.stopTickLocked()
	if !r.active {
		return nil
	}

	f := r.file
	w := r.writer
	r.resetLocked()

	var err error
	if w != nil {
		if flushErr := w.Flush(); flushErr != nil {
			err = fmt.Errorf("flush workout on detach: %w", flushErr)
		}
	}
	if f != nil {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close workout on detach: %w", closeErr)
		}
	}
	return err
}

// Resume reopens an unclosed workout JSONL file if it is within maxGap of its last sample.
// Any crash-corrupted partial trailing line is truncated. If a Summary record is already present,
// Resume returns (false, nil). If the gap exceeds maxGap, the workout is finalized as incomplete
// and Resume returns (false, nil).
func (r *Recorder) Resume(id string, snap control.Snapshot, meta SessionMeta, maxGap time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.store == nil {
		return false, nil
	}
	if r.active {
		return false, errors.New("recorder already active")
	}

	path, err := r.store.filePath(id)
	if err != nil {
		return false, err
	}

	scanned, err := scanAndTruncateWorkout(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("scan workout %q for resume: %w", id, err)
	}
	if !scanned.hasHeader || scanned.hasSummary {
		return false, nil
	}

	lastTS := scanned.lastTS
	if lastTS.IsZero() {
		lastTS = scanned.header.StartedAt
	}

	now := r.nowFn().UTC()
	gap := now.Sub(lastTS)
	if gap < 0 {
		// Guard against NTP / clock backward jumps making a valid session look stale.
		gap = 0
	}
	if maxGap > 0 && gap > maxGap {
		if err := r.store.FinalizeIncomplete(id, lastTS); err != nil {
			return false, fmt.Errorf("finalize stale workout %q: %w", id, err)
		}
		return false, nil
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return false, fmt.Errorf("reopen workout %q for append: %w", id, err)
	}

	r.active = true
	r.id = id
	r.filePath = path
	r.file = f
	r.writer = bufio.NewWriter(f)
	r.startedAt = scanned.header.StartedAt
	r.samples = scanned.samples
	r.maxElapsed = scanned.maxElapsed
	r.acc = scanned.acc

	r.startTickLoopLocked()
	return true, nil
}

func (r *Recorder) startLocked(snap control.Snapshot, meta SessionMeta) error {
	if r.store == nil {
		return nil
	}
	if err := os.MkdirAll(r.store.Dir(), 0o755); err != nil {
		return fmt.Errorf("create workouts dir: %w", err)
	}

	now := r.nowFn().UTC()
	id := fmt.Sprintf("%s_%s", now.Format("2006-01-02T15-04-05Z"), shortHexID())
	path := filepath.Join(r.store.Dir(), id+".jsonl")

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("open workout file %q: %w", path, err)
	}

	w := bufio.NewWriter(f)
	hdr := Header{
		Type:          RecordHeader,
		SchemaVersion: SchemaVersion,
		ID:            id,
		StartedAt:     now,
		AppVersion:    meta.AppVersion,
		HRDevice:      meta.HRDevice,
		FanDevice:     meta.FanDevice,
		Curve:         meta.Curve,
	}
	if err := writeJSONLine(w, hdr); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write workout header: %w", err)
	}

	r.active = true
	r.id = id
	r.filePath = path
	r.file = f
	r.writer = w
	r.startedAt = now
	r.samples = 0
	r.maxElapsed = 0
	r.acc = newStatsAccumulator()

	if err := r.writeSampleLocked(snap, meta); err != nil {
		_ = r.abortLocked()
		return err
	}

	r.startTickLoopLocked()

	return nil
}

func (r *Recorder) startTickLoopLocked() {
	if r.stateFn != nil && r.sampleEvery > 0 {
		stopCh := make(chan struct{})
		doneCh := make(chan struct{})
		r.stopTick = stopCh
		r.tickDone = doneCh
		interval := r.sampleEvery
		stateFn := r.stateFn
		go r.tickLoop(interval, stateFn, stopCh, doneCh)
	}
}

func (r *Recorder) tickLoop(interval time.Duration, stateFn func() (control.Snapshot, SessionMeta), stopCh <-chan struct{}, doneCh chan<- struct{}) {
	defer close(doneCh)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			snap, meta := stateFn()
			r.mu.Lock()
			if !r.active {
				r.mu.Unlock()
				return
			}
			if !snap.Running {
				_ = r.stopLockedWithoutWait()
				r.mu.Unlock()
				return
			}
			_ = r.writeSampleLocked(snap, meta)
			r.mu.Unlock()
		}
	}
}

func (r *Recorder) writeSampleLocked(snap control.Snapshot, meta SessionMeta) error {
	now := r.nowFn().UTC()
	elapsed := int(now.Sub(r.startedAt).Seconds())
	if elapsed < r.maxElapsed {
		elapsed = r.maxElapsed
	}
	if elapsed < 0 {
		elapsed = 0
	}
	r.maxElapsed = elapsed
	metrics := MetricsFromSnapshot(snap, meta.ExtraMetrics)
	smp := Sample{
		Type:        RecordSample,
		Timestamp:   now,
		ElapsedSec:  elapsed,
		Mode:        string(snap.Mode),
		HRConnected: snap.HRConnected,
		Metrics:     metrics,
	}
	if err := writeJSONLine(r.writer, smp); err != nil {
		return fmt.Errorf("write workout sample: %w", err)
	}
	if err := r.writer.Flush(); err != nil {
		return fmt.Errorf("flush workout sample: %w", err)
	}
	r.samples++
	r.acc.Add(metrics)
	return nil
}

func (r *Recorder) stopTickLocked() {
	stopCh := r.stopTick
	doneCh := r.tickDone
	r.stopTick = nil
	r.tickDone = nil

	if stopCh != nil {
		close(stopCh)
		if doneCh != nil {
			// Release mutex briefly so tickLoop cannot deadlock if it is mid-tick.
			r.mu.Unlock()
			<-doneCh
			r.mu.Lock()
		}
	}
}

func (r *Recorder) resetLocked() {
	r.active = false
	r.id = ""
	r.filePath = ""
	r.file = nil
	r.writer = nil
	r.acc = nil
	r.samples = 0
	r.maxElapsed = 0
}

func (r *Recorder) stopLocked() error {
	r.stopTickLocked()
	if !r.active {
		return nil
	}
	return r.finalizeLocked()
}

func (r *Recorder) stopLockedWithoutWait() error {
	if r.stopTick != nil {
		close(r.stopTick)
		r.stopTick = nil
		r.tickDone = nil
	}
	return r.finalizeLocked()
}

func (r *Recorder) finalizeLocked() error {
	now := r.nowFn().UTC()
	dur := now.Sub(r.startedAt)
	if dur < 0 {
		dur = 0
	}

	path := r.filePath
	f := r.file
	w := r.writer
	minDur := r.minDuration
	acc := r.acc
	sampleCount := r.samples
	maxElapsed := r.maxElapsed

	r.resetLocked()

	if dur < minDur {
		if f != nil {
			_ = f.Close()
		}
		if path != "" {
			_ = os.Remove(path)
		}
		return nil
	}

	durSec := int(dur.Seconds())
	if durSec < maxElapsed {
		durSec = maxElapsed
	}

	summary := Summary{
		Type:        RecordSummary,
		EndedAt:     now,
		DurationSec: durSec,
		SampleCount: sampleCount,
		Stats:       acc.Summary(),
	}
	var writeErr error
	if w != nil {
		if err := writeJSONLine(w, summary); err != nil {
			writeErr = fmt.Errorf("write workout summary: %w", err)
		} else if err := w.Flush(); err != nil {
			writeErr = fmt.Errorf("flush workout summary: %w", err)
		}
	}
	if f != nil {
		if err := f.Close(); err != nil && writeErr == nil {
			writeErr = fmt.Errorf("close workout file: %w", err)
		}
	}
	return writeErr
}

func (r *Recorder) abortLocked() error {
	if r.stopTick != nil {
		close(r.stopTick)
		r.stopTick = nil
		r.tickDone = nil
	}
	f := r.file
	path := r.filePath
	r.resetLocked()
	if f != nil {
		_ = f.Close()
	}
	if path != "" {
		_ = os.Remove(path)
	}
	return nil
}

func writeJSONLine(w *bufio.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := w.Write(b); err != nil {
		return err
	}
	return w.WriteByte('\n')
}

func shortHexID() string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
