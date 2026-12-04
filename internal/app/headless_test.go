package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/state"
)

type fakeHeadlessBridge struct {
	mu           sync.Mutex
	loop         *control.Loop
	fan          *domain.FanDevice
	autoHR       *domain.HRDevice
	resumedID    string
	syncCalls    int
	persistCalls int
	notifyCalls  int
	cancelCalls  int
}

func (b *fakeHeadlessBridge) SetLoop(loop *control.Loop) {
	b.mu.Lock()
	b.loop = loop
	b.mu.Unlock()
}

func (b *fakeHeadlessBridge) SetDevices(_ *domain.HRDevice, fan *domain.FanDevice) {
	b.mu.Lock()
	b.fan = fan
	b.mu.Unlock()
}

func (b *fakeHeadlessBridge) ResumeWorkout(id string, _ time.Duration) (bool, error) {
	b.mu.Lock()
	b.resumedID = id
	b.mu.Unlock()
	return true, nil
}

func (b *fakeHeadlessBridge) SyncWorkout() {
	b.mu.Lock()
	b.syncCalls++
	b.mu.Unlock()
}

func (b *fakeHeadlessBridge) PersistState(_ bool) {
	b.mu.Lock()
	b.persistCalls++
	b.mu.Unlock()
}

func (b *fakeHeadlessBridge) Notify() {
	b.mu.Lock()
	b.notifyCalls++
	b.mu.Unlock()
}

func (b *fakeHeadlessBridge) StartHRAutoConnect(dev domain.HRDevice) {
	b.mu.Lock()
	cp := dev
	b.autoHR = &cp
	b.mu.Unlock()
}

func (b *fakeHeadlessBridge) CancelHRStream() {
	b.mu.Lock()
	b.cancelCalls++
	b.mu.Unlock()
}

type fakeFanCtrl struct{ dev domain.FanDevice }

func (f *fakeFanCtrl) SetSpeed(_ context.Context, _ int) error { return nil }
func (f *fakeFanCtrl) Off(_ context.Context) error             { return nil }
func (f *fakeFanCtrl) Info() domain.FanDevice                  { return f.dev }

type fakeHRSource struct{}

func (s *fakeHRSource) Scan(ctx context.Context) (<-chan domain.HRDevice, error) {
	ch := make(chan domain.HRDevice)
	close(ch)
	return ch, nil
}
func (s *fakeHRSource) Connect(ctx context.Context, _ string) (<-chan domain.HRReading, error) {
	ch := make(chan domain.HRReading)
	close(ch)
	return ch, nil
}
func (s *fakeHRSource) Close() error { return nil }

type fakeFanDiscoverer struct{}

func (d *fakeFanDiscoverer) Scan(ctx context.Context) (<-chan domain.FanDevice, error) {
	ch := make(chan domain.FanDevice, 1)
	ch <- domain.FanDevice{ID: "mock-fan", Name: "Mock Fan", IP: "127.0.0.1", Port: 80}
	close(ch)
	return ch, nil
}

func TestRunHeadlessRestoresStateAndTicks(t *testing.T) {
	cfg := config.Default()
	cfg.HRDeviceID = "ble:hr-1"
	cfg.HRDeviceName = "Polar H10"
	cfg.FanDeviceID = "shelly-1"
	cfg.FanHost = "192.168.1.50:80"

	bridge := &fakeHeadlessBridge{}
	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- RunHeadless(ctx, HeadlessOptions{
			HRSource:      &fakeHRSource{},
			FanDiscoverer: &fakeFanDiscoverer{},
			FanFactory: func(dev domain.FanDevice) domain.FanController {
				return &fakeFanCtrl{dev: dev}
			},
			Config: cfg,
			Bridge: bridge,
			RuntimeState: state.RuntimeState{
				Version: state.CurrentVersion,
				Fan: state.FanState{
					Running:     true,
					Mode:        "MANUAL",
					ManualSpeed: 55,
					LastSpeed:   55,
				},
				ActiveWorkout: &state.ActiveWorkoutState{ID: "wk-123"},
			},
			StateExists:  true,
			TickInterval: 10 * time.Millisecond,
		})
	}()

	time.Sleep(40 * time.Millisecond)
	cancel()

	if err := <-errCh; err != nil {
		t.Fatalf("RunHeadless() error: %v", err)
	}

	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	if bridge.resumedID != "wk-123" {
		t.Fatalf("resumedID = %q, want wk-123", bridge.resumedID)
	}
	if bridge.autoHR == nil || bridge.autoHR.ID != "ble:hr-1" {
		t.Fatalf("autoHR = %+v, want ble:hr-1", bridge.autoHR)
	}
	if bridge.cancelCalls == 0 || bridge.persistCalls < 2 {
		t.Fatalf("expected cancel & persist calls, got cancel=%d persist=%d", bridge.cancelCalls, bridge.persistCalls)
	}
}

func TestRunHeadlessMockDiscovery(t *testing.T) {
	bridge := &fakeHeadlessBridge{}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := RunHeadless(ctx, HeadlessOptions{
		HRSource:      &fakeHRSource{},
		FanDiscoverer: &fakeFanDiscoverer{},
		FanFactory: func(dev domain.FanDevice) domain.FanController {
			return &fakeFanCtrl{dev: dev}
		},
		Config:       config.Default(),
		UseMock:      true,
		Bridge:       bridge,
		TickInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("RunHeadless() error: %v", err)
	}
}
