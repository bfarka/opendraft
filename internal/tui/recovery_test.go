package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/state"
	"github.com/bfarka/opendraft/internal/workout"
)

func TestRebuildLoopPreservesState(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	m := NewModel(ctx, nil, nil, nil, "", cfg)

	m.loop.SetManualSpeed(ctx, 70)
	m.loop.Start(ctx)
	m.loop.HandleHR(ctx, domain.HRReading{BPM: 145, Timestamp: time.Now()})

	m.cfg.MaxSpeed = 90
	m.rebuildLoop()

	snap := m.loop.State()
	if !snap.Running || snap.Mode != control.ModeManual || snap.ManualSpeed != 70 || !snap.HRConnected || snap.BPM != 145 {
		t.Fatalf("rebuildLoop() did not preserve loop state: %+v", snap)
	}
}

func TestDashboardShowsRecAndGraceHint(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.HRDeviceID = "hr-1"
	cfg.FanDeviceID = "fan-1"
	cfg.FanHost = "192.168.1.50"

	store := workout.NewStore(t.TempDir())
	rec := workout.NewRecorder(store)
	rec.SetMinDuration(0)
	defer func() { _ = rec.Close() }()

	m := NewModel(ctx, nil, nil, nil, "", cfg).
		WithWorkoutRecorder(rec).
		WithRestoredRuntimeState(state.RuntimeState{
			Version: state.CurrentVersion,
			Fan: state.FanState{
				Running:   true,
				Mode:      "AUTO",
				LastSpeed: 65,
			},
		}, 15*time.Minute)

	view := m.viewDashboardScreen()
	if !strings.Contains(view, "REC ") {
		t.Fatalf("expected REC indicator in dashboard view:\n%s", view)
	}
	if !strings.Contains(view, "Holding last speed while HR reconnects…") {
		t.Fatalf("expected HR grace hint in dashboard view:\n%s", view)
	}
}
