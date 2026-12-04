package control

import (
	"context"
	"sync"
	"time"

	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"
)

// Mode represents whether fan speed is driven by HR or set manually.
type Mode string

const (
	ModeAuto   Mode = "AUTO"
	ModeManual Mode = "MANUAL"
)

// RestoredState holds persisted fan control state to seed a Loop on startup.
type RestoredState struct {
	Mode        Mode
	ManualSpeed int
	LastSpeed   int
}

// Snapshot is a point-in-time view of the control loop state.
type Snapshot struct {
	Running       bool
	BPM           uint8
	EffectiveBPM  uint8
	WindowCount   int
	WindowSeconds int
	Percentile    int
	LastHRAt      time.Time
	ManualSpeed   int
	TargetSpeed   int
	AppliedSpeed  int
	Mode          Mode
	HRConnected   bool
	LastErr       string
}

// Loop coordinates HR readings, speed mapping, rate-limiting, manual overrides, and disconnect safety.
type Loop struct {
	mapper        domain.SpeedMapper
	fan           domain.FanController
	minInterval   time.Duration
	minDelta      int
	hrTimeout     time.Duration
	hrGracePeriod time.Duration
	retryInterval time.Duration
	nowFn         func() time.Time
	telemetry     *telemetry.Manager

	mu              sync.Mutex
	idleCond        *sync.Cond
	running         bool
	mode            Mode
	bpm             uint8
	effectiveBPM    uint8
	window          *HRWindow
	percentile      int
	lastHRAt        time.Time
	hrConnected     bool
	manualSpeed     int
	restoredSpeed   int
	holdingRestored bool
	hrGraceUntil    time.Time
	targetSpeed     int
	appliedSpeed    int
	lastSentAt      time.Time
	lastAttemptAt   time.Time
	hasSent         bool
	lastErr         string

	applyNotify   chan struct{}
	stopWorker    chan struct{}
	workerDone    chan struct{}
	workerStarted bool
	workerClosed  bool
	applyPending  bool
	applyBusy     bool
	pendingSpeed  int
	pendingFan    domain.FanController
	pendingCtx    context.Context
	onApplied     func()
}

// NewLoop creates a Loop with sensible rate-limiting and timeout defaults.
func NewLoop(mapper domain.SpeedMapper, fan domain.FanController) *Loop {
	l := &Loop{
		mapper:        mapper,
		fan:           fan,
		minInterval:   500 * time.Millisecond,
		minDelta:      2,
		hrTimeout:     10 * time.Second,
		hrGracePeriod: 45 * time.Second,
		retryInterval: 3 * time.Second,
		nowFn:         time.Now,
		mode:          ModeAuto,
		window:        NewHRWindow(120),
		percentile:    80,
		applyNotify:   make(chan struct{}, 1),
		stopWorker:    make(chan struct{}),
		workerDone:    make(chan struct{}),
	}
	l.idleCond = sync.NewCond(&l.mu)
	return l
}

// State returns a thread-safe copy of the current control loop snapshot.
func (l *Loop) State() Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.snapshotLocked()
}

// SetTelemetry attaches an optional telemetry Manager for lifecycle and error logging.
func (l *Loop) SetTelemetry(t *telemetry.Manager) {
	l.mu.Lock()
	l.telemetry = t
	l.mu.Unlock()
}

// SetOnApplied registers a callback invoked outside the loop mutex whenever a fan command finishes.
func (l *Loop) SetOnApplied(fn func()) {
	l.mu.Lock()
	l.onApplied = fn
	l.mu.Unlock()
}

// WaitIdle blocks until any queued or in-flight fan command has completed.
func (l *Loop) WaitIdle() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for l.applyPending || l.applyBusy {
		l.idleCond.Wait()
	}
}

// Close stops the background fan worker goroutine and waits for it to exit.
func (l *Loop) Close() {
	l.mu.Lock()
	if l.workerClosed {
		l.mu.Unlock()
		return
	}
	l.workerClosed = true
	started := l.workerStarted
	close(l.stopWorker)
	l.mu.Unlock()
	if started {
		<-l.workerDone
	}
}

// Restore seeds the loop with persisted mode, manual speed, and last target speed
// prior to starting. In AUTO mode, if Start is called before HR reconnects,
// LastSpeed is held for the HR reconnect grace period.
func (l *Loop) Restore(st RestoredState) Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	if st.Mode == ModeAuto || st.Mode == ModeManual {
		l.mode = st.Mode
	}
	l.manualSpeed = clampPercent(st.ManualSpeed)
	l.restoredSpeed = clampPercent(st.LastSpeed)
	if l.mode == ModeManual && !l.running {
		l.targetSpeed = l.manualSpeed
	}
	return l.snapshotLocked()
}

// Start enables fan control and immediately turns the fan on.
func (l *Loop) Start(ctx context.Context) Snapshot {
	l.mu.Lock()
	l.running = true
	if l.mode == ModeAuto {
		eff := l.effectiveHRLocked()
		if l.hrConnected && eff > 0 {
			l.targetSpeed = clampPercent(l.mapper.Map(eff))
			l.holdingRestored = false
			l.hrGraceUntil = time.Time{}
			l.restoredSpeed = 0
		} else if !l.hrConnected && l.restoredSpeed > 0 {
			l.targetSpeed = l.restoredSpeed
			l.holdingRestored = true
			l.hrGraceUntil = l.nowFn().Add(l.hrGracePeriod)
			l.restoredSpeed = 0
		} else if l.mapper != nil {
			l.targetSpeed = clampPercent(l.mapper.Map(1))
			l.holdingRestored = false
			l.hrGraceUntil = time.Time{}
		}
	} else {
		l.holdingRestored = false
		l.hrGraceUntil = time.Time{}
		l.restoredSpeed = 0
		if l.manualSpeed == 0 && l.mapper != nil {
			l.manualSpeed = clampPercent(l.mapper.Map(1))
		}
		l.targetSpeed = l.manualSpeed
	}
	l.maybeApplyLocked(ctx, true)
	snap := l.snapshotLocked()
	tel := l.telemetry
	l.mu.Unlock()
	if tel != nil {
		tel.LogEvent(ctx, otellog.SeverityInfo, "loop_started", "Fan control loop started", attribute.String("mode", string(snap.Mode)))
	}
	return snap
}

// Stop pauses fan control and turns the fan off.
func (l *Loop) Stop(ctx context.Context) Snapshot {
	l.mu.Lock()
	l.running = false
	l.holdingRestored = false
	l.hrGraceUntil = time.Time{}
	l.restoredSpeed = 0
	l.targetSpeed = 0
	l.maybeApplyLocked(ctx, true)
	snap := l.snapshotLocked()
	tel := l.telemetry
	l.mu.Unlock()
	if tel != nil {
		tel.LogEvent(ctx, otellog.SeverityInfo, "loop_stopped", "Fan control loop stopped")
	}
	return snap
}

// SetMapper updates the active SpeedMapper and re-evaluates speed if running in AUTO mode.
func (l *Loop) SetMapper(ctx context.Context, mapper domain.SpeedMapper) Snapshot {
	l.mu.Lock()
	l.mapper = mapper
	if l.running && l.mode == ModeAuto && l.hrConnected {
		l.targetSpeed = clampPercent(l.mapper.Map(l.effectiveHRLocked()))
		l.maybeApplyLocked(ctx, true)
	}
	snap := l.snapshotLocked()
	l.mu.Unlock()
	return snap
}

// SetFan updates the active FanController and re-applies the current speed if running.
func (l *Loop) SetFan(ctx context.Context, fan domain.FanController) Snapshot {
	l.mu.Lock()
	l.fan = fan
	if l.running {
		l.maybeApplyLocked(ctx, true)
	}
	snap := l.snapshotLocked()
	l.mu.Unlock()
	return snap
}

// SetWindowConfig updates the rolling window duration and percentile and re-evaluates speed in AUTO mode.
func (l *Loop) SetWindowConfig(ctx context.Context, windowSeconds, percentile int) Snapshot {
	l.mu.Lock()
	if percentile <= 0 {
		percentile = 80
	} else if percentile > 100 {
		percentile = 100
	}
	l.window.Resize(windowSeconds)
	l.percentile = percentile
	l.effectiveBPM = l.window.Percentile(l.percentile)
	if l.mode == ModeAuto && l.hrConnected {
		l.targetSpeed = clampPercent(l.mapper.Map(l.effectiveHRLocked()))
		if l.running {
			l.maybeApplyLocked(ctx, true)
		}
	}
	snap := l.snapshotLocked()
	l.mu.Unlock()
	return snap
}

// History appends the rolling HR window samples (oldest to newest) to dst and returns it.
func (l *Loop) History(dst []uint8) []uint8 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.window.History(dst)
}

// HandleHR processes a new heart rate reading and updates the fan when running in AUTO mode.
func (l *Loop) HandleHR(ctx context.Context, r domain.HRReading) Snapshot {
	l.mu.Lock()
	ts := r.Timestamp
	if ts.IsZero() {
		ts = l.nowFn()
	}
	l.bpm = r.BPM
	l.lastHRAt = ts
	l.hrConnected = true
	l.holdingRestored = false
	l.hrGraceUntil = time.Time{}
	l.restoredSpeed = 0
	l.window.Add(r.BPM, ts)
	l.effectiveBPM = l.window.Percentile(l.percentile)
	if l.mode == ModeAuto {
		l.targetSpeed = clampPercent(l.mapper.Map(l.effectiveHRLocked()))
		if l.running {
			l.maybeApplyLocked(ctx, false)
		}
	}
	snap := l.snapshotLocked()
	l.mu.Unlock()
	return snap
}

// SetMode switches between ModeAuto and ModeManual.
func (l *Loop) SetMode(ctx context.Context, mode Mode) Snapshot {
	l.mu.Lock()
	prev := l.mode
	l.mode = mode
	if mode == ModeManual {
		l.holdingRestored = false
		l.hrGraceUntil = time.Time{}
	} else if mode == ModeAuto && l.hrConnected {
		l.holdingRestored = false
		l.hrGraceUntil = time.Time{}
		l.targetSpeed = clampPercent(l.mapper.Map(l.effectiveHRLocked()))
		if l.running {
			l.maybeApplyLocked(ctx, true)
		}
	}
	snap := l.snapshotLocked()
	tel := l.telemetry
	l.mu.Unlock()
	if tel != nil && prev != mode {
		tel.LogEvent(ctx, otellog.SeverityInfo, "mode_changed", "Control loop mode changed", attribute.String("mode", string(mode)))
	}
	return snap
}

// SetManualSpeed switches to ModeManual and applies the requested speed (0..100) if running.
func (l *Loop) SetManualSpeed(ctx context.Context, percent int) Snapshot {
	l.mu.Lock()
	l.mode = ModeManual
	l.holdingRestored = false
	l.hrGraceUntil = time.Time{}
	l.manualSpeed = clampPercent(percent)
	l.targetSpeed = l.manualSpeed
	if l.running {
		l.maybeApplyLocked(ctx, true)
	}
	snap := l.snapshotLocked()
	l.mu.Unlock()
	return snap
}

// CheckTimeout verifies whether the HR stream has gone stale (or the startup
// restored-speed grace period has expired) and drops the fan to 0% in AUTO mode.
func (l *Loop) CheckTimeout(ctx context.Context) Snapshot {
	l.mu.Lock()
	now := l.nowFn()
	timedOut := false
	if l.hrConnected && !l.lastHRAt.IsZero() && now.Sub(l.lastHRAt) > l.hrTimeout {
		timedOut = true
		l.hrConnected = false
		l.bpm = 0
		l.effectiveBPM = 0
		l.window.Reset()
		if l.mode == ModeAuto {
			l.targetSpeed = 0
			if l.running {
				l.maybeApplyLocked(ctx, true)
			}
		}
	} else if l.running && l.mode == ModeAuto && !l.hrConnected && l.holdingRestored && !l.hrGraceUntil.IsZero() && !now.Before(l.hrGraceUntil) {
		l.holdingRestored = false
		l.hrGraceUntil = time.Time{}
		l.targetSpeed = 0
		l.maybeApplyLocked(ctx, true)
	}
	snap := l.snapshotLocked()
	tel := l.telemetry
	l.mu.Unlock()
	if timedOut && tel != nil {
		tel.LogEvent(ctx, otellog.SeverityWarn, "hr_timeout", "Heart rate stream timed out")
	}
	return snap
}

// Reconcile retries applying the target speed with backoff whenever the loop is running
// and the previous fan command failed or has not yet succeeded.
func (l *Loop) Reconcile(ctx context.Context) Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.running || l.fan == nil {
		return l.snapshotLocked()
	}
	if l.lastErr == "" && l.hasSent {
		return l.snapshotLocked()
	}
	now := l.nowFn()
	if !l.lastAttemptAt.IsZero() && now.Sub(l.lastAttemptAt) < l.retryInterval {
		return l.snapshotLocked()
	}
	l.maybeApplyLocked(ctx, true)
	return l.snapshotLocked()
}

func (l *Loop) maybeApplyLocked(ctx context.Context, force bool) {
	if l.fan == nil || l.workerClosed {
		return
	}
	now := l.nowFn()
	delta := l.targetSpeed - l.appliedSpeed
	if delta < 0 {
		delta = -delta
	}

	if !force && l.hasSent {
		if l.targetSpeed == l.appliedSpeed && !l.applyPending {
			return
		}
		if delta < l.minDelta && l.targetSpeed != 0 {
			return
		}
		if now.Sub(l.lastSentAt) < l.minInterval {
			return
		}
	}

	l.lastAttemptAt = now
	l.pendingSpeed = l.targetSpeed
	l.pendingFan = l.fan
	l.pendingCtx = ctx
	l.applyPending = true
	if !l.workerStarted {
		l.workerStarted = true
		go l.runFanWorker()
	}
	select {
	case l.applyNotify <- struct{}{}:
	default:
	}
}

func (l *Loop) runFanWorker() {
	defer close(l.workerDone)
	for {
		select {
		case <-l.stopWorker:
			l.mu.Lock()
			l.applyPending = false
			l.applyBusy = false
			l.idleCond.Broadcast()
			l.mu.Unlock()
			return
		case <-l.applyNotify:
		}

		for {
			l.mu.Lock()
			if l.workerClosed {
				l.applyPending = false
				l.applyBusy = false
				l.idleCond.Broadcast()
				l.mu.Unlock()
				return
			}
			if !l.applyPending || l.pendingFan == nil {
				l.applyBusy = false
				l.idleCond.Broadcast()
				l.mu.Unlock()
				break
			}
			speed := l.pendingSpeed
			fan := l.pendingFan
			ctx := l.pendingCtx
			l.applyPending = false
			l.applyBusy = true
			l.mu.Unlock()

			if ctx == nil {
				ctx = context.Background()
			}
			var err error
			if speed == 0 {
				err = fan.Off(ctx)
			} else {
				err = fan.SetSpeed(ctx, speed)
			}

			now := l.nowFn()
			l.mu.Lock()
			var tel *telemetry.Manager
			if err != nil {
				l.lastErr = err.Error()
				tel = l.telemetry
			} else {
				l.lastErr = ""
				l.appliedSpeed = speed
				l.lastSentAt = now
				l.hasSent = true
			}
			onApplied := l.onApplied
			hasMore := l.applyPending && !l.workerClosed
			if !hasMore {
				l.applyBusy = false
				l.idleCond.Broadcast()
			}
			l.mu.Unlock()

			if err != nil && tel != nil {
				tel.LogEvent(ctx, otellog.SeverityError, "fan_error", err.Error(), attribute.Int("target_speed", speed))
			}
			if onApplied != nil {
				onApplied()
			}
			if !hasMore {
				break
			}
		}
	}
}

func (l *Loop) effectiveHRLocked() uint8 {
	if l.effectiveBPM > 0 {
		return l.effectiveBPM
	}
	return l.bpm
}

func (l *Loop) snapshotLocked() Snapshot {
	return Snapshot{
		Running:       l.running,
		BPM:           l.bpm,
		EffectiveBPM:  l.effectiveBPM,
		WindowCount:   l.window.Count(),
		WindowSeconds: l.window.Capacity(),
		Percentile:    l.percentile,
		LastHRAt:      l.lastHRAt,
		ManualSpeed:   l.manualSpeed,
		TargetSpeed:   l.targetSpeed,
		AppliedSpeed:  l.appliedSpeed,
		Mode:          l.mode,
		HRConnected:   l.hrConnected,
		LastErr:       l.lastErr,
	}
}
