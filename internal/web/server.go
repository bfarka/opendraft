package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/workout"
)

//go:embed static/*
var staticFS embed.FS

// NewHandler returns an http.Handler serving the embedded WebUI and JSON/SSE API.
func NewHandler(bridge *Bridge) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, bridge.Snapshot())
	})

	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch, cancel := bridge.Subscribe()
		defer cancel()

		if err := writeSSE(w, flusher, bridge.Snapshot()); err != nil {
			return
		}

		heartbeat := time.NewTicker(2 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case st, ok := <-ch:
				if !ok {
					return
				}
				if err := writeSSE(w, flusher, st); err != nil {
					return
				}
			case <-heartbeat.C:
				if err := writeSSE(w, flusher, bridge.Snapshot()); err != nil {
					return
				}
			}
		}
	})

	mux.HandleFunc("GET /api/ekg", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch, cancel := bridge.SubscribeEKG()
		defer cancel()

		if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
			return
		}
		flusher.Flush()

		type ekgPayload struct {
			TS         int64   `json:"ts"`
			SensorTSNs uint64  `json:"sensor_ts_ns"`
			SampleRate int     `json:"sample_rate"`
			Samples    []int32 `json:"samples"`
		}

		heartbeat := time.NewTicker(10 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case pkt, ok := <-ch:
				if !ok {
					return
				}
				b, err := json.Marshal(ekgPayload{
					TS:         pkt.Timestamp.UnixMilli(),
					SensorTSNs: pkt.SensorTSNs,
					SampleRate: pkt.SampleRate,
					Samples:    pkt.SamplesUV,
				})
				if err != nil {
					continue
				}
				if _, err := fmt.Fprintf(w, "event: ekg\ndata: %s\n\n", b); err != nil {
					return
				}
				flusher.Flush()
			case <-heartbeat.C:
				if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("POST /api/start", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, bridge.Start())
	})

	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, bridge.Stop())
	})

	mux.HandleFunc("POST /api/telemetry", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		st, err := bridge.SetTelemetryEnabled(body.Enabled)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/mode", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Mode string `json:"mode"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		mode := control.Mode(strings.ToUpper(strings.TrimSpace(body.Mode)))
		st, err := bridge.SetMode(mode)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/speed", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Speed int `json:"speed"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		st, err := bridge.SetManualSpeed(body.Speed)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/curve", func(w http.ResponseWriter, r *http.Request) {
		var body CurveConfig
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		st, err := bridge.UpdateCurve(body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Transport string `json:"transport"`
		}
		if r.Body != nil && r.ContentLength != 0 {
			if err := decodeJSON(r, &body); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		st, err := bridge.StartScanWithTransport(body.Transport)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/scan/stop", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, bridge.StopScan())
	})

	mux.HandleFunc("POST /api/devices/hr", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		st, err := bridge.ConnectHR(strings.TrimSpace(body.ID))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/devices/fan", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		st, err := bridge.SelectFan(strings.TrimSpace(body.ID))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/devices/trainer", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		st, err := bridge.ConnectTrainer(strings.TrimSpace(body.ID))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/hr/reconnect", func(w http.ResponseWriter, r *http.Request) {
		st, err := bridge.ReconnectHR()
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("GET /api/workouts", func(w http.ResponseWriter, r *http.Request) {
		store := bridge.WorkoutStore()
		if store == nil {
			writeJSON(w, http.StatusOK, map[string]any{"workouts": []workout.WorkoutOverview{}})
			return
		}
		list, err := store.List()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"workouts": list})
	})

	mux.HandleFunc("GET /api/workouts/{id}", func(w http.ResponseWriter, r *http.Request) {
		store := bridge.WorkoutStore()
		if store == nil {
			writeErr(w, http.StatusNotFound, workout.ErrNotFound.Error())
			return
		}
		detail, err := store.Get(r.PathValue("id"))
		if err != nil {
			writeWorkoutErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	mux.HandleFunc("GET /api/workouts/{id}/ecg/summary", func(w http.ResponseWriter, r *http.Request) {
		store := bridge.WorkoutStore()
		if store == nil {
			writeErr(w, http.StatusNotFound, workout.ErrNotFound.Error())
			return
		}
		summary, err := store.GetECGSummary(r.PathValue("id"))
		if err != nil {
			writeWorkoutErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, summary)
	})

	mux.HandleFunc("GET /api/workouts/{id}/ecg/strip", func(w http.ResponseWriter, r *http.Request) {
		store := bridge.WorkoutStore()
		if store == nil {
			writeErr(w, http.StatusNotFound, workout.ErrNotFound.Error())
			return
		}
		q := r.URL.Query()
		startSec, _ := strconv.ParseFloat(q.Get("start_s"), 64)
		durSec, _ := strconv.ParseFloat(q.Get("duration_s"), 64)
		if durSec <= 0 {
			durSec = 10
		}
		strip, err := store.GetECGStrip(r.PathValue("id"), startSec, durSec)
		if err != nil {
			writeWorkoutErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, strip)
	})

	mux.HandleFunc("GET /api/workouts/{id}/export", func(w http.ResponseWriter, r *http.Request) {
		store := bridge.WorkoutStore()
		if store == nil {
			writeErr(w, http.StatusNotFound, workout.ErrNotFound.Error())
			return
		}
		id := r.PathValue("id")
		format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
		if format == "" {
			format = "jsonl"
		}
		switch format {
		case "jsonl":
			f, err := store.OpenRaw(id)
			if err != nil {
				writeWorkoutErr(w, err)
				return
			}
			defer func() { _ = f.Close() }()
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+".jsonl"))
			_, _ = io.Copy(w, f)
		case "csv":
			detail, err := store.Get(id)
			if err != nil {
				writeWorkoutErr(w, err)
				return
			}
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+".csv"))
			if err := workout.WriteCSV(w, detail); err != nil {
				return
			}
		default:
			writeErr(w, http.StatusBadRequest, "unsupported export format (expected jsonl or csv)")
		}
	})

	mux.HandleFunc("DELETE /api/workouts/{id}", func(w http.ResponseWriter, r *http.Request) {
		store := bridge.WorkoutStore()
		if store == nil {
			writeErr(w, http.StatusNotFound, workout.ErrNotFound.Error())
			return
		}
		if err := store.Delete(r.PathValue("id")); err != nil {
			writeWorkoutErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	})

	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(fmt.Sprintf("embed static fs: %v", err))
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))

	return mux
}

// StartServer binds addr, serves the WebUI until ctx is cancelled, and returns the bound address.
func StartServer(ctx context.Context, addr string, bridge *Bridge) (string, <-chan error, error) {
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return "", nil, fmt.Errorf("listen %s: %w", addr, err)
	}

	srv := &http.Server{
		Handler:           NewHandler(bridge),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		defer close(errCh)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	return ln.Addr().String(), errCh, nil
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, st State) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

func decodeJSON(r *http.Request, dst any) error {
	defer func() { _ = r.Body.Close() }()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeWorkoutErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, workout.ErrInvalidID):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, workout.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
