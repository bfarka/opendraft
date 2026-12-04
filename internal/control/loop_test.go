package control

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/domain"
)

type fakeFan struct {
	speeds []int
	offs   int
}

func (f *fakeFan) SetSpeed(_ context.Context, percent int) error {
	f.speeds = append(f.speeds, percent)
	return nil
}

func (f *fakeFan) Off(_ context.Context) error {
	f.offs++
	f.speeds = append(f.speeds, 0)
	return nil
}

func (f *fakeFan) Info() domain.FanDevice {
	return domain.FanDevice{ID: "fake", Name: "Fake Fan"}
}

func TestLoopStartStopAutoRateLimitingManualAndTimeout(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	fan := &fakeFan{}
	mapper := LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}
	loop := NewLoop(mapper, fan)
	loop.nowFn = func() time.Time { return now }

	ctx := context.Background()

	// While stopped, HR updates BPM & TargetSpeed but does NOT drive the fan.
	snap := loop.HandleHR(ctx, domain.HRReading{BPM: 110, Timestamp: now})
	if snap.Running || snap.BPM != 110 || snap.TargetSpeed != 15 || snap.AppliedSpeed != 0 || len(fan.speeds) != 0 {
		t.Fatalf("expected stopped loop not to drive fan, got %+v (calls=%v)", snap, fan.speeds)
	}

	// Start applies current target speed immediately (15% for 110 bpm <= 120).
	defer loop.Close()
	loop.Start(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if !snap.Running || snap.AppliedSpeed != 15 || len(fan.speeds) != 1 {
		t.Fatalf("expected Start() to apply 15%%, got %+v (calls=%v)", snap, fan.speeds)
	}

	// Within minInterval, quick change is rate-limited.
	now = now.Add(100 * time.Millisecond)
	loop.HandleHR(ctx, domain.HRReading{BPM: 140, Timestamp: now})
	loop.WaitIdle()
	snap = loop.State()
	if snap.AppliedSpeed != 15 || len(fan.speeds) != 1 {
		t.Fatalf("expected rate-limit to hold 15, got %+v (calls=%v)", snap, fan.speeds)
	}

	// After minInterval, 165 bpm -> 100%.
	now = now.Add(600 * time.Millisecond)
	loop.HandleHR(ctx, domain.HRReading{BPM: 165, Timestamp: now})
	loop.WaitIdle()
	snap = loop.State()
	if snap.AppliedSpeed != 100 || len(fan.speeds) != 2 {
		t.Fatalf("expected updated speed 100, got %+v (calls=%v)", snap, fan.speeds)
	}

	// Manual override switches mode and applies immediately.
	loop.SetManualSpeed(ctx, 35)
	loop.WaitIdle()
	snap = loop.State()
	if snap.Mode != ModeManual || snap.AppliedSpeed != 35 {
		t.Fatalf("expected MANUAL 35, got %+v", snap)
	}

	// HR updates in MANUAL mode do not overwrite manual speed.
	now = now.Add(1 * time.Second)
	loop.HandleHR(ctx, domain.HRReading{BPM: 165, Timestamp: now})
	loop.WaitIdle()
	snap = loop.State()
	if snap.AppliedSpeed != 35 {
		t.Fatalf("expected MANUAL mode to keep 35, got %+v", snap)
	}

	// Switch back to AUTO applies current HR speed immediately.
	loop.SetMode(ctx, ModeAuto)
	loop.WaitIdle()
	snap = loop.State()
	if snap.Mode != ModeAuto || snap.AppliedSpeed != 100 {
		t.Fatalf("expected AUTO 100, got %+v", snap)
	}

	// Stop turns fan off.
	loop.Stop(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if snap.Running || snap.AppliedSpeed != 0 || fan.offs == 0 {
		t.Fatalf("expected Stop() to turn fan off, got %+v (offs=%d)", snap, fan.offs)
	}

	// Start again and verify HR timeout turns fan off.
	loop.Start(ctx)
	loop.WaitIdle()
	now = now.Add(15 * time.Second)
	loop.CheckTimeout(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if snap.HRConnected || snap.AppliedSpeed != 0 {
		t.Fatalf("expected HR timeout to turn fan off, got %+v", snap)
	}
}

func TestLoopStartAlwaysTurnsSwitchOnAndStopTurnsOff(t *testing.T) {
	fan := &fakeFan{}
	mapper := LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}
	loop := NewLoop(mapper, fan)
	ctx := context.Background()

	// Start before any HR reading arrives -> turns Shelly ON at MinSpeed (15%).
	loop.Start(ctx)
	loop.WaitIdle()
	snap := loop.State()
	if !snap.Running || snap.AppliedSpeed != 15 || len(fan.speeds) != 1 || fan.speeds[0] != 15 {
		t.Fatalf("expected Start() to turn fan ON at 15%%, got %+v (calls=%v)", snap, fan.speeds)
	}

	// Stop -> turns Shelly OFF (0%).
	loop.Stop(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if snap.Running || snap.AppliedSpeed != 0 || fan.offs != 1 {
		t.Fatalf("expected Stop() to turn fan OFF, got %+v (offs=%d)", snap, fan.offs)
	}
}

func TestLoopUsesPercentileWindowAndClearsOnTimeout(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	fan := &fakeFan{}
	mapper := LinearMapper{MinHR: 120, MaxHR: 160, MinSpeed: 20, MaxSpeed: 100}
	loop := NewLoop(mapper, fan)
	loop.nowFn = func() time.Time { return now }
	ctx := context.Background()

	loop.SetWindowConfig(ctx, 10, 80)
	loop.Start(ctx)
	loop.WaitIdle()

	// Feed 10 readings: 8x 120 bpm, 2x 160 bpm.
	// P80 of 10 samples = rank 8 = 120 bpm -> 20%.
	for i := 0; i < 8; i++ {
		now = now.Add(time.Second)
		loop.HandleHR(ctx, domain.HRReading{BPM: 120, Timestamp: now})
	}
	for i := 0; i < 2; i++ {
		now = now.Add(time.Second)
		loop.HandleHR(ctx, domain.HRReading{BPM: 160, Timestamp: now})
	}
	loop.WaitIdle()
	snap := loop.State()
	if snap.BPM != 160 || snap.EffectiveBPM != 120 || snap.TargetSpeed != 20 {
		t.Fatalf("expected live=160, p80=120, target=20%%; got %+v", snap)
	}

	// Add one more 160 bpm (evicts a 120 -> 7x 120, 3x 160 -> rank 8 = 160 bpm -> 100%).
	now = now.Add(time.Second)
	snap = loop.HandleHR(ctx, domain.HRReading{BPM: 160, Timestamp: now})
	loop.WaitIdle()
	if snap.EffectiveBPM != 160 || snap.TargetSpeed != 100 {
		t.Fatalf("expected p80=160, target=100%%; got %+v", snap)
	}

	// Timeout clears the window.
	now = now.Add(15 * time.Second)
	loop.CheckTimeout(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if snap.WindowCount != 0 || snap.EffectiveBPM != 0 || snap.AppliedSpeed != 0 {
		t.Fatalf("expected cleared window after timeout, got %+v", snap)
	}
}

func TestLoopSettersAndHistory(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	fan1 := &fakeFan{}
	fan2 := &fakeFan{}
	loop := NewLoop(LinearMapper{MinHR: 120, MaxHR: 160, MinSpeed: 20, MaxSpeed: 100}, fan1)
	loop.nowFn = func() time.Time { return now }
	ctx := context.Background()

	loop.Start(ctx)
	loop.HandleHR(ctx, domain.HRReading{BPM: 140, Timestamp: now})
	loop.WaitIdle()
	if hist := loop.History(nil); len(hist) != 120 || hist[len(hist)-1] != 140 {
		t.Fatalf("History() len=%d last=%d, want len=120 last=140", len(hist), hist[len(hist)-1])
	}

	// SetMapper re-evaluates target speed immediately when running in AUTO mode.
	loop.SetMapper(ctx, LinearMapper{MinHR: 100, MaxHR: 140, MinSpeed: 20, MaxSpeed: 100})
	loop.WaitIdle()
	snap := loop.State()
	if snap.TargetSpeed != 100 || snap.AppliedSpeed != 100 {
		t.Fatalf("SetMapper() got target=%d applied=%d, want 100/100", snap.TargetSpeed, snap.AppliedSpeed)
	}

	// SetFan switches fan and applies current target speed immediately.
	loop.SetFan(ctx, fan2)
	loop.WaitIdle()
	snap = loop.State()
	if snap.AppliedSpeed != 100 || len(fan2.speeds) != 1 || fan2.speeds[0] != 100 {
		t.Fatalf("SetFan() got %+v (fan2=%v)", snap, fan2.speeds)
	}

	// SetWindowConfig clamps out-of-range percentile values.
	if s := loop.SetWindowConfig(ctx, 60, 0); s.Percentile != 80 {
		t.Fatalf("SetWindowConfig(0) percentile = %d, want 80", s.Percentile)
	}
	if s := loop.SetWindowConfig(ctx, 60, 150); s.Percentile != 100 {
		t.Fatalf("SetWindowConfig(150) percentile = %d, want 100", s.Percentile)
	}
}

type flakyFan struct {
	failRemaining int
	speeds        []int
}

func (f *flakyFan) SetSpeed(_ context.Context, percent int) error {
	if f.failRemaining > 0 {
		f.failRemaining--
		return errors.New("dial tcp: connection refused")
	}
	f.speeds = append(f.speeds, percent)
	return nil
}

func (f *flakyFan) Off(_ context.Context) error {
	if f.failRemaining > 0 {
		f.failRemaining--
		return errors.New("dial tcp: connection refused")
	}
	f.speeds = append(f.speeds, 0)
	return nil
}

func (f *flakyFan) Info() domain.FanDevice {
	return domain.FanDevice{ID: "flaky-fan", Name: "Flaky Fan"}
}

func TestLoopRestoreAndGracePeriod(t *testing.T) {
	tests := []struct {
		name           string
		restore        RestoredState
		start          bool
		hrAfter        *uint8
		advanceBefore  time.Duration
		wantMode       Mode
		wantManual     int
		wantTarget     int
		wantApplied    int
		wantAfterCheck int
	}{
		{
			name:        "stopped manual restore preserves mode and manual speed",
			restore:     RestoredState{Mode: ModeManual, ManualSpeed: 55, LastSpeed: 55},
			start:       false,
			wantMode:    ModeManual,
			wantManual:  55,
			wantTarget:  55,
			wantApplied: 0,
		},
		{
			name:           "running manual restore applies manual speed immediately",
			restore:        RestoredState{Mode: ModeManual, ManualSpeed: 65, LastSpeed: 65},
			start:          true,
			wantMode:       ModeManual,
			wantManual:     65,
			wantTarget:     65,
			wantApplied:    65,
			wantAfterCheck: 65,
		},
		{
			name:           "running auto restore holds last speed during grace then drops to 0",
			restore:        RestoredState{Mode: ModeAuto, ManualSpeed: 40, LastSpeed: 72},
			start:          true,
			advanceBefore:  46 * time.Second,
			wantMode:       ModeAuto,
			wantManual:     40,
			wantTarget:     72,
			wantApplied:    72,
			wantAfterCheck: 0,
		},
		{
			name:           "running auto restore transitions to HR control on HandleHR",
			restore:        RestoredState{Mode: ModeAuto, ManualSpeed: 40, LastSpeed: 72},
			start:          true,
			hrAfter:        func() *uint8 { v := uint8(160); return &v }(),
			advanceBefore:  1 * time.Second,
			wantMode:       ModeAuto,
			wantManual:     40,
			wantTarget:     72,
			wantApplied:    72,
			wantAfterCheck: 100,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
			fan := &fakeFan{}
			loop := NewLoop(LinearMapper{MinHR: 120, MaxHR: 160, MinSpeed: 20, MaxSpeed: 100}, fan)
			loop.nowFn = func() time.Time { return now }
			loop.hrGracePeriod = 45 * time.Second
			ctx := context.Background()

			snap := loop.Restore(tc.restore)
			if tc.start {
				loop.Start(ctx)
				loop.WaitIdle()
				snap = loop.State()
			}
			if snap.Mode != tc.wantMode || snap.ManualSpeed != tc.wantManual || snap.TargetSpeed != tc.wantTarget || snap.AppliedSpeed != tc.wantApplied {
				t.Fatalf("initial snap = %+v, want mode=%s manual=%d target=%d applied=%d",
					snap, tc.wantMode, tc.wantManual, tc.wantTarget, tc.wantApplied)
			}

			if tc.start {
				now = now.Add(tc.advanceBefore)
				if tc.hrAfter != nil {
					loop.HandleHR(ctx, domain.HRReading{BPM: *tc.hrAfter, Timestamp: now})
				}
				loop.CheckTimeout(ctx)
				loop.WaitIdle()
				after := loop.State()
				if after.TargetSpeed != tc.wantAfterCheck || after.AppliedSpeed != tc.wantAfterCheck {
					t.Fatalf("after CheckTimeout = %+v, want target/applied=%d", after, tc.wantAfterCheck)
				}
			}
		})
	}
}

func TestLoopReconcileRetryWithBackoff(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	fan := &flakyFan{failRemaining: 2}
	loop := NewLoop(LinearMapper{MinHR: 120, MaxHR: 160, MinSpeed: 20, MaxSpeed: 100}, fan)
	loop.nowFn = func() time.Time { return now }
	loop.retryInterval = 3 * time.Second
	ctx := context.Background()

	loop.Restore(RestoredState{Mode: ModeManual, ManualSpeed: 60})
	loop.Start(ctx) // attempt 1 fails
	loop.WaitIdle()
	snap := loop.State()
	if snap.LastErr == "" || snap.AppliedSpeed != 0 {
		t.Fatalf("expected initial failure, got %+v", snap)
	}

	// Within backoff (< 3s): Reconcile should not retry yet.
	now = now.Add(1 * time.Second)
	loop.Reconcile(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if snap.LastErr == "" || len(fan.speeds) != 0 {
		t.Fatalf("expected backoff skip, got %+v speeds=%v", snap, fan.speeds)
	}

	// Past backoff (3s): attempt 2 fails.
	now = now.Add(3 * time.Second)
	loop.Reconcile(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if snap.LastErr == "" || len(fan.speeds) != 0 {
		t.Fatalf("expected second failure, got %+v", snap)
	}

	// Past backoff (3s): attempt 3 succeeds!
	now = now.Add(3 * time.Second)
	loop.Reconcile(ctx)
	loop.WaitIdle()
	snap = loop.State()
	if snap.LastErr != "" || snap.AppliedSpeed != 60 || len(fan.speeds) != 1 || fan.speeds[0] != 60 {
		t.Fatalf("expected reconcile success, got %+v speeds=%v", snap, fan.speeds)
	}
}

type blockingFan struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once

	mu     sync.Mutex
	speeds []int
}

func (f *blockingFan) SetSpeed(_ context.Context, percent int) error {
	f.once.Do(func() { close(f.started) })
	<-f.release
	f.mu.Lock()
	f.speeds = append(f.speeds, percent)
	f.mu.Unlock()
	return nil
}

func (f *blockingFan) Off(_ context.Context) error {
	<-f.release
	f.mu.Lock()
	f.speeds = append(f.speeds, 0)
	f.mu.Unlock()
	return nil
}

func (f *blockingFan) Info() domain.FanDevice {
	return domain.FanDevice{ID: "blocking-fan", Name: "Blocking Fan"}
}

func TestLoopNonBlockingSlowFanAndCoalescing(t *testing.T) {
	fan := &blockingFan{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	loop := NewLoop(LinearMapper{MinHR: 120, MaxHR: 160, MinSpeed: 20, MaxSpeed: 100}, fan)
	defer loop.Close()

	var appliedCount int
	var cbMu sync.Mutex
	loop.SetOnApplied(func() {
		cbMu.Lock()
		appliedCount++
		cbMu.Unlock()
	})

	ctx := context.Background()
	loop.Start(ctx)
	<-fan.started // first SetSpeed(20) is now in-flight and blocked

	// State(), HandleHR(), and SetManualSpeed() must return immediately without blocking on fan I/O.
	done := make(chan Snapshot, 1)
	go func() {
		loop.SetManualSpeed(ctx, 40)
		loop.SetManualSpeed(ctx, 55)
		loop.SetManualSpeed(ctx, 80)
		done <- loop.State()
	}()

	select {
	case snap := <-done:
		if snap.TargetSpeed != 80 {
			t.Fatalf("expected TargetSpeed=80 while fan is blocked, got %+v", snap)
		}
	case <-time.After(500 * time.Millisecond):
		close(fan.release)
		t.Fatal("State/SetManualSpeed blocked while FanController was stalled")
	}

	// Unblock fan: intermediate speeds (40, 55) should coalesce to 80.
	close(fan.release)
	loop.WaitIdle()

	snap := loop.State()
	if snap.AppliedSpeed != 80 {
		t.Fatalf("expected coalesced AppliedSpeed=80, got %+v", snap)
	}
	fan.mu.Lock()
	speeds := append([]int(nil), fan.speeds...)
	fan.mu.Unlock()
	if len(speeds) != 2 || speeds[0] != 20 || speeds[1] != 80 {
		t.Fatalf("expected coalesced fan calls [20 80], got %v", speeds)
	}
	cbMu.Lock()
	gotCB := appliedCount
	cbMu.Unlock()
	if gotCB != 2 {
		t.Fatalf("expected 2 onApplied callbacks, got %d", gotCB)
	}
}
