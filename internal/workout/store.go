package workout

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrNotFound indicates the requested workout file does not exist.
	ErrNotFound = errors.New("workout not found")
	// ErrInvalidID indicates a malformed or unsafe workout ID.
	ErrInvalidID = errors.New("invalid workout id")
)

// Store manages reading, listing, deleting, and exporting JSONL workout files.
type Store struct {
	dir string
}

// NewStore creates a Store rooted at dir.
func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

// Dir returns the directory path where workout files are stored.
func (s *Store) Dir() string {
	return s.dir
}

// ValidateID verifies that id is a safe filename stem (alphanumeric, '-', '_').
func ValidateID(id string) error {
	if id == "" || len(id) > 128 {
		return ErrInvalidID
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isValid := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '-' || c == '_'
		if !isValid {
			return ErrInvalidID
		}
	}
	return nil
}

func (s *Store) filePath(id string) (string, error) {
	if err := ValidateID(id); err != nil {
		return "", err
	}
	return filepath.Join(s.dir, id+".jsonl"), nil
}

// List returns all stored workouts sorted newest-first.
func (s *Store) List() ([]WorkoutOverview, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []WorkoutOverview{}, nil
		}
		return nil, fmt.Errorf("read workouts dir %q: %w", s.dir, err)
	}

	out := make([]WorkoutOverview, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".jsonl")
		if err := ValidateID(id); err != nil {
			continue
		}
		ov, err := s.readOverview(filepath.Join(s.dir, entry.Name()), id)
		if err != nil {
			continue
		}
		out = append(out, ov)
	}

	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.After(out[j].StartedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// Get loads the full workout detail (header, summary, samples) for id.
func (s *Store) Get(id string) (*WorkoutDetail, error) {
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

	detail, err := parseWorkout(f, id, true)
	if err != nil {
		return nil, fmt.Errorf("parse workout %q: %w", id, err)
	}
	return detail, nil
}

// OpenRaw opens the raw JSONL file for streaming download.
func (s *Store) OpenRaw(id string) (*os.File, error) {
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
	return f, nil
}

// Delete removes the stored workout file for id.
func (s *Store) Delete(id string) error {
	path, err := s.filePath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return fmt.Errorf("delete workout %q: %w", id, err)
	}
	return nil
}

type scannedWorkout struct {
	header     Header
	hasHeader  bool
	hasSummary bool
	samples    int
	acc        *statsAccumulator
	lastTS     time.Time
	maxElapsed int
}

// scanAndTruncateWorkout reads a JSONL workout file, recovers its header, sample stats,
// and timestamps, and truncates any crash-corrupted partial trailing line back to the last valid '\n'.
func scanAndTruncateWorkout(path string) (scannedWorkout, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if err != nil {
		return scannedWorkout{}, err
	}
	defer func() { _ = f.Close() }()

	res := scannedWorkout{
		acc: newStatsAccumulator(),
	}

	reader := bufio.NewReader(f)
	var offset int64
	var lastValidOffset int64

	for {
		lineBytes, readErr := reader.ReadBytes('\n')
		if len(lineBytes) > 0 {
			hasNewline := lineBytes[len(lineBytes)-1] == '\n'
			trimmed := strings.TrimSpace(string(lineBytes))
			offset += int64(len(lineBytes))

			if !hasNewline && trimmed == "" {
				// Partial trailing line without newline (crash mid-write).
				break
			}
			if trimmed == "" {
				lastValidOffset = offset
				if readErr != nil {
					break
				}
				continue
			}

			var env struct {
				Type RecordType `json:"type"`
			}
			if err := json.Unmarshal([]byte(trimmed), &env); err != nil {
				// Corrupt JSON line; stop and truncate back to lastValidOffset.
				break
			}

			valid := true
			switch env.Type {
			case RecordHeader:
				if err := json.Unmarshal([]byte(trimmed), &res.header); err == nil {
					res.hasHeader = true
				} else {
					valid = false
				}
			case RecordSample:
				var smp Sample
				if err := json.Unmarshal([]byte(trimmed), &smp); err == nil {
					res.samples++
					if smp.Timestamp.After(res.lastTS) {
						res.lastTS = smp.Timestamp
					}
					if smp.ElapsedSec > res.maxElapsed {
						res.maxElapsed = smp.ElapsedSec
					}
					res.acc.Add(smp.Metrics)
				} else {
					valid = false
				}
			case RecordSummary:
				if err := json.Unmarshal([]byte(trimmed), &Summary{}); err == nil {
					res.hasSummary = true
				} else {
					valid = false
				}
			}

			if !valid {
				break
			}
			lastValidOffset = offset
		}

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return scannedWorkout{}, readErr
		}
	}

	if info, err := f.Stat(); err == nil && info.Size() > lastValidOffset {
		if err := f.Truncate(lastValidOffset); err != nil {
			return scannedWorkout{}, fmt.Errorf("truncate partial trailing line: %w", err)
		}
	}

	return res, nil
}

// FinalizeIncomplete appends a Summary record to an unclosed workout file using endedAt
// (or the last recorded sample timestamp if endedAt is zero). It is a no-op if already finalized.
func (s *Store) FinalizeIncomplete(id string, endedAt time.Time) error {
	path, err := s.filePath(id)
	if err != nil {
		return err
	}
	scanned, err := scanAndTruncateWorkout(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrNotFound
		}
		return fmt.Errorf("scan workout %q: %w", id, err)
	}
	if !scanned.hasHeader {
		return fmt.Errorf("workout %q: missing header record", id)
	}
	if scanned.hasSummary {
		return nil
	}

	ended := endedAt.UTC()
	if ended.IsZero() {
		ended = scanned.lastTS.UTC()
	}
	if ended.IsZero() {
		ended = scanned.header.StartedAt.UTC()
	}

	dur := int(ended.Sub(scanned.header.StartedAt).Seconds())
	if dur < scanned.maxElapsed {
		dur = scanned.maxElapsed
	}
	if dur < 0 {
		dur = 0
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open workout %q for finalize: %w", id, err)
	}
	defer func() { _ = f.Close() }()

	w := bufio.NewWriter(f)
	summary := Summary{
		Type:        RecordSummary,
		EndedAt:     ended,
		DurationSec: dur,
		SampleCount: scanned.samples,
		Stats:       scanned.acc.Summary(),
	}
	if err := writeJSONLine(w, summary); err != nil {
		return fmt.Errorf("write summary for %q: %w", id, err)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("flush summary for %q: %w", id, err)
	}
	return nil
}

func (s *Store) readOverview(path, fallbackID string) (WorkoutOverview, error) {
	f, err := os.Open(path)
	if err != nil {
		return WorkoutOverview{}, err
	}
	defer func() { _ = f.Close() }()

	detail, err := parseWorkout(f, fallbackID, false)
	if err != nil {
		return WorkoutOverview{}, err
	}
	return WorkoutOverview{
		ID:          detail.Header.ID,
		StartedAt:   detail.Header.StartedAt,
		EndedAt:     detail.Summary.EndedAt,
		DurationSec: detail.Summary.DurationSec,
		SampleCount: detail.Summary.SampleCount,
		HRDevice:    detail.Header.HRDevice,
		FanDevice:   detail.Header.FanDevice,
		Stats:       detail.Summary.Stats,
		Incomplete:  detail.Incomplete,
	}, nil
}

func parseWorkout(r io.Reader, fallbackID string, keepSamples bool) (*WorkoutDetail, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	var (
		hasHeader  bool
		hasSummary bool
		header     Header
		summary    Summary
		samples    []Sample
		acc        = newStatsAccumulator()
		sampleCnt  int
		lastTS     time.Time
		maxElapsed int
	)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var env struct {
			Type RecordType `json:"type"`
		}
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			continue
		}
		switch env.Type {
		case RecordHeader:
			if err := json.Unmarshal([]byte(line), &header); err == nil {
				hasHeader = true
			}
		case RecordSample:
			var smp Sample
			if err := json.Unmarshal([]byte(line), &smp); err != nil {
				continue
			}
			sampleCnt++
			if smp.Timestamp.After(lastTS) {
				lastTS = smp.Timestamp
			}
			if smp.ElapsedSec > maxElapsed {
				maxElapsed = smp.ElapsedSec
			}
			acc.Add(smp.Metrics)
			if keepSamples {
				samples = append(samples, smp)
			}
		case RecordSummary:
			if err := json.Unmarshal([]byte(line), &summary); err == nil {
				hasSummary = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if !hasHeader {
		return nil, errors.New("missing header record")
	}
	if header.ID == "" {
		header.ID = fallbackID
	}

	incomplete := false
	if !hasSummary {
		incomplete = true
		ended := lastTS
		if ended.IsZero() {
			ended = header.StartedAt
		}
		dur := maxElapsed
		if dur == 0 && !ended.IsZero() && !header.StartedAt.IsZero() {
			dur = int(ended.Sub(header.StartedAt).Seconds())
			if dur < 0 {
				dur = 0
			}
		}
		summary = Summary{
			Type:        RecordSummary,
			EndedAt:     ended,
			DurationSec: dur,
			SampleCount: sampleCnt,
			Stats:       acc.Summary(),
		}
	}

	if samples == nil {
		samples = []Sample{}
	}

	return &WorkoutDetail{
		Header:     header,
		Summary:    summary,
		Samples:    samples,
		Incomplete: incomplete,
	}, nil
}

// WriteCSV writes detail's samples as a flat CSV table with sorted metric columns.
func WriteCSV(w io.Writer, detail *WorkoutDetail) error {
	if detail == nil {
		return errors.New("nil workout detail")
	}
	cols := orderedMetricColumns(detail.Samples)
	cw := csv.NewWriter(w)

	header := make([]string, 0, 4+len(cols))
	header = append(header, "timestamp", "elapsed_s", "mode", "hr_connected")
	header = append(header, cols...)
	if err := cw.Write(header); err != nil {
		return err
	}

	row := make([]string, 4+len(cols))
	for _, s := range detail.Samples {
		row[0] = s.Timestamp.Format(time.RFC3339)
		row[1] = strconv.Itoa(s.ElapsedSec)
		row[2] = s.Mode
		row[3] = strconv.FormatBool(s.HRConnected)
		for i, k := range cols {
			if v, ok := s.Metrics[k]; ok {
				row[4+i] = strconv.FormatFloat(v, 'f', -1, 64)
			} else {
				row[4+i] = ""
			}
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}

	cw.Flush()
	return cw.Error()
}

func orderedMetricColumns(samples []Sample) []string {
	preferred := []string{"hr_bpm", "effective_bpm", "fan_target_pct", "fan_applied_pct"}
	seen := make(map[string]struct{})
	for _, s := range samples {
		for k := range s.Metrics {
			seen[k] = struct{}{}
		}
	}

	cols := make([]string, 0, len(seen))
	for _, p := range preferred {
		if _, ok := seen[p]; ok {
			cols = append(cols, p)
			delete(seen, p)
		}
	}
	rest := make([]string, 0, len(seen))
	for k := range seen {
		rest = append(rest, k)
	}
	sort.Strings(rest)
	return append(cols, rest...)
}

type metricAcc struct {
	min   float64
	max   float64
	sum   float64
	count int
}

type statsAccumulator struct {
	metrics map[string]*metricAcc
}

func newStatsAccumulator() *statsAccumulator {
	return &statsAccumulator{metrics: make(map[string]*metricAcc)}
}

func (a *statsAccumulator) Add(m map[string]float64) {
	for k, v := range m {
		acc, ok := a.metrics[k]
		if !ok {
			a.metrics[k] = &metricAcc{min: v, max: v, sum: v, count: 1}
			continue
		}
		if v < acc.min {
			acc.min = v
		}
		if v > acc.max {
			acc.max = v
		}
		acc.sum += v
		acc.count++
	}
}

func (a *statsAccumulator) Summary() map[string]MetricStats {
	out := make(map[string]MetricStats, len(a.metrics))
	for k, acc := range a.metrics {
		avg := 0.0
		if acc.count > 0 {
			avg = acc.sum / float64(acc.count)
		}
		out[k] = MetricStats{
			Min:   acc.min,
			Max:   acc.max,
			Avg:   avg,
			Count: acc.count,
		}
	}
	return out
}
