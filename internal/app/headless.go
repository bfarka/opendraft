package app

import (
	"context"
	"time"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/state"
	"github.com/bfarka/opendraft/internal/telemetry"
	"github.com/bfarka/opendraft/internal/workout"
)

// HeadlessBridge is the control/UI bridge interface required by RunHeadless.
type HeadlessBridge interface {
	SetLoop(loop *control.Loop)
	SetDevices(hr *domain.HRDevice, fan *domain.FanDevice)
	ResumeWorkout(id string, maxGap time.Duration) (bool, error)
	SyncWorkout()
	PersistState(force bool)
	Notify()
	StartHRAutoConnect(dev domain.HRDevice)
	CancelHRStream()
}

// HeadlessOptions configures RunHeadless.
type HeadlessOptions struct {
	HRSource        domain.HeartRateSource
	FanDiscoverer   domain.FanDiscoverer
	FanFactory      FanFactory
	Config          config.Config
	UseMock         bool
	Bridge          HeadlessBridge
	Telemetry       *telemetry.Manager
	WorkoutRecorder *workout.Recorder
	RuntimeState    state.RuntimeState
	StateExists     bool
	TickInterval    time.Duration
}

// RunHeadless runs the fan control loop without a TUI until ctx is cancelled.
func RunHeadless(ctx context.Context, opts HeadlessOptions) error {
	cfg := opts.Config
	mapper := control.LinearMapper{
		MinHR:    cfg.MinHR,
		MaxHR:    cfg.MaxHR,
		MinSpeed: cfg.MinSpeed,
		MaxSpeed: cfg.MaxSpeed,
	}

	var fanDev *domain.FanDevice
	var fanCtrl domain.FanController
	if cfg.HasSavedDevices() {
		d := cfg.SavedFanDevice()
		fanDev = &d
		if opts.FanFactory != nil {
			fanCtrl = opts.FanFactory(d)
		}
	} else if opts.UseMock && opts.FanDiscoverer != nil {
		scanCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		ch, err := opts.FanDiscoverer.Scan(scanCtx)
		if err == nil {
			if d, ok := <-ch; ok {
				fanDev = &d
				if opts.FanFactory != nil {
					fanCtrl = opts.FanFactory(d)
				}
			}
		}
		cancel()
	}

	loop := control.NewLoop(mapper, fanCtrl)
	defer loop.Close()
	loop.SetTelemetry(opts.Telemetry)
	loop.SetWindowConfig(ctx, cfg.WindowSeconds, cfg.Percentile)
	if opts.StateExists {
		loop.Restore(control.RestoredState{
			Mode:        control.Mode(opts.RuntimeState.Fan.Mode),
			ManualSpeed: opts.RuntimeState.Fan.ManualSpeed,
			LastSpeed:   opts.RuntimeState.Fan.LastSpeed,
		})
	}
	if opts.Bridge != nil {
		opts.Bridge.SetLoop(loop)
		opts.Bridge.SetDevices(nil, fanDev)
	}

	shouldRun := !opts.StateExists || opts.RuntimeState.Fan.Running
	if shouldRun {
		loop.Start(ctx)
		if opts.Bridge != nil {
			if opts.StateExists && opts.RuntimeState.ActiveWorkout != nil && opts.RuntimeState.ActiveWorkout.ID != "" {
				_, _ = opts.Bridge.ResumeWorkout(opts.RuntimeState.ActiveWorkout.ID, cfg.RecoveryWindow())
			}
			opts.Bridge.SyncWorkout()
		}
	}
	if opts.Bridge != nil {
		opts.Bridge.PersistState(true)
		opts.Bridge.Notify()
	}

	targetHRID := cfg.SavedHRDeviceID()
	if opts.UseMock && targetHRID == "" {
		targetHRID = "mock-polar-h10"
	}
	if targetHRID != "" && opts.HRSource != nil && opts.Bridge != nil {
		hrDev := domain.HRDevice{ID: targetHRID, Name: cfg.SavedHRDeviceName()}
		if hrDev.Name == "" {
			if targetHRID == "mock-polar-h10" {
				hrDev.Name = "Polar H10 Mock"
			} else {
				hrDev.Name = targetHRID
			}
		}
		opts.Bridge.StartHRAutoConnect(hrDev)
	}

	tickInterval := opts.TickInterval
	if tickInterval <= 0 {
		tickInterval = time.Second
	}
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			if opts.Bridge != nil {
				opts.Bridge.CancelHRStream()
				opts.Bridge.PersistState(true)
			}
			if loop.State().Running {
				if opts.WorkoutRecorder != nil {
					_ = opts.WorkoutRecorder.Detach()
				}
				return nil
			}
			if opts.WorkoutRecorder != nil {
				_ = opts.WorkoutRecorder.Close()
			}
			return nil
		case <-ticker.C:
			loop.CheckTimeout(ctx)
			loop.Reconcile(ctx)
			if opts.Bridge != nil {
				opts.Bridge.Notify()
			}
		}
	}
}
