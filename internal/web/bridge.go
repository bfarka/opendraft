package web

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/logging"
	"github.com/bfarka/opendraft/internal/state"
	"github.com/bfarka/opendraft/internal/telemetry"
	"github.com/bfarka/opendraft/internal/version"
	"github.com/bfarka/opendraft/internal/workout"
)

// CurveConfig holds the editable HR-to-fan curve and rolling window parameters.
type CurveConfig struct {
	MinHR         uint8 `json:"min_hr"`
	MaxHR         uint8 `json:"max_hr"`
	MinSpeed      int   `json:"min_speed"`
	MaxSpeed      int   `json:"max_speed"`
	WindowSeconds int   `json:"window_seconds"`
	Percentile    int   `json:"percentile"`
}

// DeviceInfo describes a connected or selected HR monitor or fan dimmer.
type DeviceInfo struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name,omitempty"`
	Host       string `json:"host,omitempty"`
	Model      string `json:"model,omitempty"`
	BatteryPct *int   `json:"battery_pct,omitempty"`
}

// DiscoveredHR describes a heart rate monitor found during scanning.
type DiscoveredHR struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	RSSI      int16  `json:"rssi"`
	Transport string `json:"transport,omitempty"`
}

// DiscoveredFan describes a Shelly dimmer found during mDNS scanning.
type DiscoveredFan struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	IP    string `json:"ip"`
	Port  int    `json:"port"`
	Model string `json:"model"`
}

// DiscoveredTrainer describes a smart trainer or power meter found during scanning.
type DiscoveredTrainer struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	RSSI       int16  `json:"rssi"`
	Transport  string `json:"transport,omitempty"`
	DeviceType string `json:"device_type,omitempty"`
}

// DiscoveryState holds active scan flags and discovered device lists.
type DiscoveryState struct {
	BLEScanning     bool                `json:"ble_scanning"`
	FanScanning     bool                `json:"fan_scanning"`
	TrainerScanning bool                `json:"trainer_scanning"`
	HRDevices       []DiscoveredHR      `json:"hr_devices"`
	FanDevices      []DiscoveredFan     `json:"fan_devices"`
	TrainerDevices  []DiscoveredTrainer `json:"trainer_devices"`
	BLEError        string              `json:"ble_error,omitempty"`
	FanError        string              `json:"fan_error,omitempty"`
	TrainerError    string              `json:"trainer_error,omitempty"`
}

// FanFactory constructs a FanController for a selected FanDevice.
type FanFactory func(dev domain.FanDevice) domain.FanController

// State is the JSON-serializable snapshot exposed by the WebUI API and SSE stream.
type State struct {
	Version             string           `json:"version"`
	Running             bool             `json:"running"`
	Mode                string           `json:"mode"`
	BPM                 uint8            `json:"bpm"`
	EffectiveBPM        uint8            `json:"effective_bpm"`
	WindowCount         int              `json:"window_count"`
	WindowSeconds       int              `json:"window_seconds"`
	Percentile          int              `json:"percentile"`
	TargetSpeed         int              `json:"target_speed"`
	AppliedSpeed        int              `json:"applied_speed"`
	HRConnected         bool             `json:"hr_connected"`
	EKGActive           bool             `json:"ekg_active"`
	LastHRAt            *time.Time       `json:"last_hr_at,omitempty"`
	ManualSpeed         int              `json:"manual_speed"`
	PowerWatts          int              `json:"power_watts"`
	CadenceRPM          int              `json:"cadence_rpm"`
	TrainerConnected    bool             `json:"trainer_connected"`
	LastErr             string           `json:"last_err,omitempty"`
	History             []int            `json:"history"`
	Curve               CurveConfig      `json:"curve"`
	HRDevice            *DeviceInfo      `json:"hr_device,omitempty"`
	FanDevice           *DeviceInfo      `json:"fan_device,omitempty"`
	TrainerDevice       *DeviceInfo      `json:"trainer_device,omitempty"`
	Discovery           DiscoveryState   `json:"discovery"`
	Telemetry           telemetry.Status `json:"telemetry"`
	StatusMsg           string           `json:"status_msg,omitempty"`
	ErrMsg              string           `json:"err_msg,omitempty"`
	RecordingWorkoutID  string           `json:"recording_workout_id,omitempty"`
	RecordingElapsedSec int              `json:"recording_elapsed_s,omitempty"`
	UpdatedAt           time.Time        `json:"updated_at"`
}

// Bridge coordinates thread-safe state access and control actions between the app and HTTP server.
type Bridge struct {
	mu                  sync.RWMutex
	ctx                 context.Context
	loop                *control.Loop
	cfgPath             string
	cfg                 config.Config
	hrDev               *domain.HRDevice
	fanDev              *domain.FanDevice
	trainerDev          *domain.TrainerDevice
	hrSource            domain.HeartRateSource
	fanDisc             domain.FanDiscoverer
	fanFactory          FanFactory
	trainerSource       domain.TrainerSource
	telemetry           *telemetry.Manager
	onDeviceSync        func(hr *domain.HRDevice, fan *domain.FanDevice, cfg config.Config, fanCtrl domain.FanController)
	scanCancel          context.CancelFunc
	scanGen             uint64
	bleScanning         bool
	fanScanning         bool
	trainerScanning     bool
	bleErr              string
	fanErr              string
	trainerErr          string
	discoveredHR        []domain.HRDevice
	discoveredFan       []domain.FanDevice
	discoveredTrainers  []domain.TrainerDevice
	hrStreamCancel      context.CancelFunc
	hrStreamGen         uint64
	trainerStreamCancel context.CancelFunc
	trainerStreamGen    uint64
	powerWatts          int
	cadenceRPM          int
	lastTrainerAt       time.Time
	lastEKGAt           time.Time
	statusMsg           string
	errMsg              string
	workoutStore        *workout.Store
	workoutRec          *workout.Recorder
	statePath           string
	lastSavedSpeed      int
	lastStateSaveAt     time.Time
	subs                map[chan State]struct{}
	ekgSubs             map[chan domain.EKGPacket]struct{}
}

// NewBridge creates a Bridge for the given control loop and configuration.
func NewBridge(ctx context.Context, loop *control.Loop, cfgPath string, cfg config.Config) *Bridge {
	if ctx == nil {
		ctx = context.Background()
	}
	return &Bridge{
		ctx:     ctx,
		loop:    loop,
		cfgPath: cfgPath,
		cfg:     cfg,
		subs:    make(map[chan State]struct{}),
		ekgSubs: make(map[chan domain.EKGPacket]struct{}),
	}
}

// SetLoop updates the active control.Loop reference and notifies subscribers.
func (b *Bridge) SetLoop(loop *control.Loop) {
	b.mu.Lock()
	b.loop = loop
	b.mu.Unlock()
	b.syncWorkout()
	b.Notify()
}

// SetTelemetry attaches the telemetry.Manager to the bridge.
func (b *Bridge) SetTelemetry(t *telemetry.Manager) {
	b.mu.Lock()
	b.telemetry = t
	b.mu.Unlock()
	b.Notify()
}

// SetTelemetryEnabled toggles OpenTelemetry ingestion on or off on demand.
func (b *Bridge) SetTelemetryEnabled(enabled bool) (State, error) {
	b.mu.RLock()
	tel := b.telemetry
	ctx := b.ctx
	cfgPath := b.cfgPath
	b.mu.RUnlock()

	if tel == nil {
		return b.Snapshot(), fmt.Errorf("telemetry manager is not configured")
	}

	var err error
	if enabled {
		err = tel.Enable(ctx)
	} else {
		err = tel.Disable(ctx)
	}
	if err != nil {
		return b.Snapshot(), err
	}

	b.mu.Lock()
	b.cfg.OTELEnabled = enabled
	cfg := b.cfg
	b.mu.Unlock()
	if cfgPath != "" {
		_ = config.Save(cfgPath, cfg)
	}

	st := b.Snapshot()
	b.Notify()
	return st, nil
}

// SetWorkout attaches a workout.Store and workout.Recorder to the bridge.
func (b *Bridge) SetWorkout(store *workout.Store, rec *workout.Recorder) {
	b.mu.Lock()
	b.workoutStore = store
	b.workoutRec = rec
	b.mu.Unlock()
	if rec != nil {
		rec.SetStateProvider(b.workoutState)
	}
}

// WorkoutStore returns the attached workout.Store, if any.
func (b *Bridge) WorkoutStore() *workout.Store {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.workoutStore
}

// SetStatePath configures the path where runtime state (state.json) is persisted.
func (b *Bridge) SetStatePath(path string) {
	b.mu.Lock()
	b.statePath = path
	b.mu.Unlock()
}

// SyncWorkout synchronizes the workout recorder with the current control loop state.
func (b *Bridge) SyncWorkout() {
	b.syncWorkout()
}

// ResumeWorkout attempts to resume an incomplete workout by ID within maxGap.
func (b *Bridge) ResumeWorkout(id string, maxGap time.Duration) (bool, error) {
	b.mu.RLock()
	rec := b.workoutRec
	b.mu.RUnlock()
	if rec == nil || id == "" {
		return false, nil
	}
	snap, meta := b.workoutState()
	return rec.Resume(id, snap, meta, maxGap)
}

// PersistState writes the current fan and active workout state to state.json.
// When force is false, it only writes in AUTO mode when target_speed changed by >= 5%
// or at least 15s have elapsed since the last save with a speed change.
func (b *Bridge) PersistState(force bool) {
	b.mu.Lock()
	statePath := b.statePath
	loop := b.loop
	rec := b.workoutRec
	lastSpeed := b.lastSavedSpeed
	lastAt := b.lastStateSaveAt
	b.mu.Unlock()

	if statePath == "" || loop == nil {
		return
	}

	snap := loop.State()
	now := time.Now().UTC()

	if !force {
		if !snap.Running || snap.Mode != control.ModeAuto {
			return
		}
		delta := snap.TargetSpeed - lastSpeed
		if delta < 0 {
			delta = -delta
		}
		if delta < 5 && (snap.TargetSpeed == lastSpeed || now.Sub(lastAt) < 15*time.Second) {
			return
		}
	}

	st := state.RuntimeState{
		Version: state.CurrentVersion,
		Fan: state.FanState{
			Running:     snap.Running,
			Mode:        string(snap.Mode),
			ManualSpeed: snap.ManualSpeed,
			LastSpeed:   snap.TargetSpeed,
			UpdatedAt:   now,
		},
		UpdatedAt: now,
	}
	if rec != nil {
		if active, ok := rec.Active(); ok {
			st.ActiveWorkout = &state.ActiveWorkoutState{
				ID:        active.ID,
				StartedAt: active.StartedAt,
			}
		}
	}

	if err := state.Save(statePath, st); err == nil {
		b.mu.Lock()
		b.lastSavedSpeed = snap.TargetSpeed
		b.lastStateSaveAt = now
		b.mu.Unlock()
	}
}

func (b *Bridge) workoutState() (control.Snapshot, workout.SessionMeta) {
	b.mu.RLock()
	loop := b.loop
	cfg := b.cfg
	hrDev := b.hrDev
	fanDev := b.fanDev
	powerWatts := b.powerWatts
	cadenceRPM := b.cadenceRPM
	lastTrainerAt := b.lastTrainerAt
	b.mu.RUnlock()

	var snap control.Snapshot
	if loop != nil {
		snap = loop.State()
	}

	meta := workout.SessionMeta{
		AppVersion: version.String(),
		Curve: &workout.CurveMeta{
			MinHR:         cfg.MinHR,
			MaxHR:         cfg.MaxHR,
			MinSpeed:      cfg.MinSpeed,
			MaxSpeed:      cfg.MaxSpeed,
			WindowSeconds: cfg.WindowSeconds,
			Percentile:    cfg.Percentile,
		},
	}
	if !lastTrainerAt.IsZero() && time.Since(lastTrainerAt) < 10*time.Second {
		meta.ExtraMetrics = map[string]float64{
			"power_w":     float64(powerWatts),
			"cadence_rpm": float64(cadenceRPM),
		}
	}
	if hrDev != nil {
		meta.HRDevice = &workout.DeviceMeta{ID: hrDev.ID, Name: hrDev.Name, BatteryPct: cfg.HRBatteryPct}
	}
	if fanDev != nil {
		host := fanDev.IP
		if host != "" && fanDev.Port > 0 && fanDev.Port != 80 {
			host = net.JoinHostPort(host, strconv.Itoa(fanDev.Port))
		}
		meta.FanDevice = &workout.DeviceMeta{
			ID:    fanDev.ID,
			Name:  fanDev.Name,
			Host:  host,
			Model: fanDev.Model,
		}
	}
	return snap, meta
}

func (b *Bridge) syncWorkout() {
	b.mu.RLock()
	rec := b.workoutRec
	b.mu.RUnlock()
	if rec == nil {
		return
	}
	snap, meta := b.workoutState()
	_ = rec.Sync(snap, meta)
}

// SetDevices updates the active HR and fan device metadata and notifies subscribers.
func (b *Bridge) SetDevices(hr *domain.HRDevice, fan *domain.FanDevice) {
	b.mu.Lock()
	if hr != nil {
		cp := *hr
		b.hrDev = &cp
	} else {
		b.hrDev = nil
	}
	if fan != nil {
		cp := *fan
		b.fanDev = &cp
	} else {
		b.fanDev = nil
	}
	b.mu.Unlock()
	b.Notify()
}

// SetConfig updates the stored configuration and notifies subscribers.
func (b *Bridge) SetConfig(cfg config.Config) {
	b.mu.Lock()
	b.cfg = cfg
	b.mu.Unlock()
	b.Notify()
}

// SetStatus updates the current status and error banner messages and notifies subscribers.
func (b *Bridge) SetStatus(statusMsg, errMsg string) {
	b.mu.Lock()
	b.statusMsg = statusMsg
	b.errMsg = errMsg
	b.mu.Unlock()
	b.Notify()
}

// Config returns a copy of the current config.Config.
func (b *Bridge) Config() config.Config {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cfg
}

// Snapshot builds a point-in-time State from the control loop and metadata.
func (b *Bridge) Snapshot() State {
	b.mu.RLock()
	loop := b.loop
	cfg := b.cfg
	hrDev := b.hrDev
	fanDev := b.fanDev
	trainerDev := b.trainerDev
	workoutRec := b.workoutRec
	lastEKGAt := b.lastEKGAt
	statusMsg := b.statusMsg
	errMsg := b.errMsg
	bleScanning := b.bleScanning
	fanScanning := b.fanScanning
	trainerScanning := b.trainerScanning
	bleErr := b.bleErr
	fanErr := b.fanErr
	trainerErr := b.trainerErr
	powerWatts := b.powerWatts
	cadenceRPM := b.cadenceRPM
	lastTrainerAt := b.lastTrainerAt
	tel := b.telemetry
	discHR := make([]DiscoveredHR, len(b.discoveredHR))
	for i, d := range b.discoveredHR {
		name := d.Name
		if name == "" {
			name = d.ID
		}
		discHR[i] = DiscoveredHR{ID: d.ID, Name: name, RSSI: d.RSSI, Transport: d.Transport}
	}
	discFan := make([]DiscoveredFan, len(b.discoveredFan))
	for i, d := range b.discoveredFan {
		name := d.Name
		if name == "" {
			name = d.ID
		}
		discFan[i] = DiscoveredFan{ID: d.ID, Name: name, IP: d.IP, Port: d.Port, Model: d.Model}
	}
	discTrainers := make([]DiscoveredTrainer, len(b.discoveredTrainers))
	for i, d := range b.discoveredTrainers {
		name := d.Name
		if name == "" {
			name = d.ID
		}
		discTrainers[i] = DiscoveredTrainer{ID: d.ID, Name: name, RSSI: d.RSSI, Transport: d.Transport, DeviceType: d.DeviceType}
	}
	b.mu.RUnlock()

	trainerConnected := !lastTrainerAt.IsZero() && time.Since(lastTrainerAt) < 10*time.Second

	s := State{
		Version:          version.String(),
		Mode:             string(control.ModeAuto),
		PowerWatts:       powerWatts,
		CadenceRPM:       cadenceRPM,
		TrainerConnected: trainerConnected,
		Curve: CurveConfig{
			MinHR:         cfg.MinHR,
			MaxHR:         cfg.MaxHR,
			MinSpeed:      cfg.MinSpeed,
			MaxSpeed:      cfg.MaxSpeed,
			WindowSeconds: cfg.WindowSeconds,
			Percentile:    cfg.Percentile,
		},
		Discovery: DiscoveryState{
			BLEScanning:     bleScanning,
			FanScanning:     fanScanning,
			TrainerScanning: trainerScanning,
			HRDevices:       discHR,
			FanDevices:      discFan,
			TrainerDevices:  discTrainers,
			BLEError:        bleErr,
			FanError:        fanErr,
			TrainerError:    trainerErr,
		},
		StatusMsg: statusMsg,
		ErrMsg:    errMsg,
		EKGActive: !lastEKGAt.IsZero() && time.Since(lastEKGAt) < 5*time.Second,
		UpdatedAt: time.Now().UTC(),
	}

	if hrDev != nil {
		name := hrDev.Name
		if name == "" {
			name = hrDev.ID
		}
		s.HRDevice = &DeviceInfo{
			ID:         hrDev.ID,
			Name:       name,
			BatteryPct: cfg.HRBatteryPct,
		}
	}
	if trainerDev != nil {
		name := trainerDev.Name
		if name == "" {
			name = trainerDev.ID
		}
		s.TrainerDevice = &DeviceInfo{
			ID:    trainerDev.ID,
			Name:  name,
			Model: trainerDev.DeviceType,
		}
	}
	if fanDev != nil {
		name := fanDev.Name
		if name == "" {
			name = fanDev.ID
		}
		host := fanDev.IP
		if host != "" && fanDev.Port > 0 && fanDev.Port != 80 {
			host = net.JoinHostPort(host, strconv.Itoa(fanDev.Port))
		}
		s.FanDevice = &DeviceInfo{
			ID:    fanDev.ID,
			Name:  name,
			Host:  host,
			Model: fanDev.Model,
		}
	}

	if loop != nil {
		snap := loop.State()
		s.Running = snap.Running
		s.Mode = string(snap.Mode)
		s.BPM = snap.BPM
		s.EffectiveBPM = snap.EffectiveBPM
		s.WindowCount = snap.WindowCount
		s.WindowSeconds = snap.WindowSeconds
		s.Percentile = snap.Percentile
		s.ManualSpeed = snap.ManualSpeed
		s.TargetSpeed = snap.TargetSpeed
		s.AppliedSpeed = snap.AppliedSpeed
		s.HRConnected = snap.HRConnected
		s.LastErr = snap.LastErr
		if !snap.LastHRAt.IsZero() {
			t := snap.LastHRAt.UTC()
			s.LastHRAt = &t
		}
		raw := loop.History(nil)
		s.History = make([]int, len(raw))
		for i, v := range raw {
			s.History[i] = int(v)
		}
		if !s.HRConnected && s.LastHRAt != nil && strings.HasPrefix(s.StatusMsg, "Connected HR:") {
			s.StatusMsg = "HR signal lost; waiting..."
		}
	}
	if s.History == nil {
		s.History = []int{}
	}
	if tel != nil {
		s.Telemetry = tel.Status()
	}
	if workoutRec != nil {
		if active, ok := workoutRec.Active(); ok {
			s.RecordingWorkoutID = active.ID
			s.RecordingElapsedSec = active.ElapsedSec
		}
	}
	return s
}

// Subscribe registers a buffered channel to receive State updates until the returned cancel func is called.
func (b *Bridge) Subscribe() (<-chan State, func()) {
	ch := make(chan State, 8)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// SubscribeEKG registers a buffered channel to receive live EKG packets until cancel is called.
func (b *Bridge) SubscribeEKG() (<-chan domain.EKGPacket, func()) {
	ch := make(chan domain.EKGPacket, 32)
	b.mu.Lock()
	if b.ekgSubs == nil {
		b.ekgSubs = make(map[chan domain.EKGPacket]struct{})
	}
	b.ekgSubs[ch] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if _, ok := b.ekgSubs[ch]; ok {
			delete(b.ekgSubs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// PublishEKG records an incoming EKG packet to the active workout (if any) and broadcasts it to EKG subscribers.
func (b *Bridge) PublishEKG(pkt domain.EKGPacket) {
	now := time.Now()
	b.mu.Lock()
	wasActive := !b.lastEKGAt.IsZero() && now.Sub(b.lastEKGAt) < 5*time.Second
	b.lastEKGAt = now
	wrec := b.workoutRec
	for ch := range b.ekgSubs {
		select {
		case ch <- pkt:
		default:
		}
	}
	b.mu.Unlock()

	if wrec != nil {
		_ = wrec.RecordEKGPacket(pkt)
	}
	if !wasActive {
		b.Notify()
	}
}

// Notify broadcasts the latest State to all active SSE subscribers without blocking.
func (b *Bridge) Notify() {
	b.syncWorkout()
	b.PersistState(false)
	b.mu.RLock()
	hasSubs := len(b.subs) > 0
	b.mu.RUnlock()
	if !hasSubs {
		return
	}

	st := b.Snapshot()
	b.mu.RLock()
	for ch := range b.subs {
		select {
		case ch <- st:
		default:
			// Drop if subscriber is lagging; next tick/update will catch up.
		}
	}
	b.mu.RUnlock()
}

// Start enables the fan control loop and notifies subscribers.
func (b *Bridge) Start() State {
	b.mu.RLock()
	loop := b.loop
	ctx := b.ctx
	b.mu.RUnlock()

	if loop != nil {
		loop.Start(ctx)
	}
	b.syncWorkout()
	b.PersistState(true)
	b.Notify()
	return b.Snapshot()
}

// Stop pauses the fan control loop, turns the fan off, and notifies subscribers.
func (b *Bridge) Stop() State {
	b.mu.RLock()
	loop := b.loop
	ctx := b.ctx
	b.mu.RUnlock()

	if loop != nil {
		loop.Stop(ctx)
	}
	b.syncWorkout()
	b.PersistState(true)
	b.Notify()
	return b.Snapshot()
}

// SetMode switches between AUTO and MANUAL modes.
func (b *Bridge) SetMode(mode control.Mode) (State, error) {
	if mode != control.ModeAuto && mode != control.ModeManual {
		return State{}, fmt.Errorf("invalid mode %q: must be AUTO or MANUAL", mode)
	}
	b.mu.RLock()
	loop := b.loop
	ctx := b.ctx
	b.mu.RUnlock()

	if loop != nil {
		loop.SetMode(ctx, mode)
	}
	b.PersistState(true)
	b.Notify()
	return b.Snapshot(), nil
}

// SetManualSpeed switches to MANUAL mode and sets the target speed (0..100).
func (b *Bridge) SetManualSpeed(speed int) (State, error) {
	if speed < 0 || speed > 100 {
		return State{}, fmt.Errorf("invalid speed %d: must be 0..100", speed)
	}
	b.mu.RLock()
	loop := b.loop
	ctx := b.ctx
	b.mu.RUnlock()

	if loop != nil {
		loop.SetManualSpeed(ctx, speed)
	}
	b.PersistState(true)
	b.Notify()
	return b.Snapshot(), nil
}

// UpdateCurve validates, persists, and applies new HR-to-fan curve and window settings.
func (b *Bridge) UpdateCurve(c CurveConfig) (State, error) {
	if c.MinHR < 40 || c.MinHR > 220 || c.MaxHR <= c.MinHR || c.MaxHR > 240 ||
		c.MinSpeed < 0 || c.MinSpeed > 100 || c.MaxSpeed < c.MinSpeed || c.MaxSpeed > 100 ||
		c.WindowSeconds < 10 || c.WindowSeconds > 600 || c.Percentile < 1 || c.Percentile > 100 {
		return State{}, fmt.Errorf("invalid curve values (BPM 40-240 with min<max, Fan 0-100%%, Window 10-600s, P 1-100%%)")
	}

	b.mu.Lock()
	b.cfg.MinHR = c.MinHR
	b.cfg.MaxHR = c.MaxHR
	b.cfg.MinSpeed = c.MinSpeed
	b.cfg.MaxSpeed = c.MaxSpeed
	b.cfg.WindowSeconds = c.WindowSeconds
	b.cfg.Percentile = c.Percentile
	cfg := b.cfg
	cfgPath := b.cfgPath
	loop := b.loop
	ctx := b.ctx
	b.mu.Unlock()

	if cfgPath != "" {
		if err := config.Save(cfgPath, cfg); err != nil {
			return State{}, fmt.Errorf("save config: %w", err)
		}
	}

	if loop != nil {
		loop.SetMapper(ctx, control.LinearMapper{
			MinHR:    cfg.MinHR,
			MaxHR:    cfg.MaxHR,
			MinSpeed: cfg.MinSpeed,
			MaxSpeed: cfg.MaxSpeed,
		})
		loop.SetWindowConfig(ctx, cfg.WindowSeconds, cfg.Percentile)
	}

	b.Notify()
	return b.Snapshot(), nil
}

// SetHardware configures the BLE HR source, fan discoverer, and fan controller factory used by WebUI discovery.
func (b *Bridge) SetHardware(hrSource domain.HeartRateSource, fanDisc domain.FanDiscoverer, fanFactory FanFactory) {
	b.mu.Lock()
	b.hrSource = hrSource
	b.fanDisc = fanDisc
	b.fanFactory = fanFactory
	b.mu.Unlock()
}

// SetTrainerSource configures the smart trainer source (e.g. ANT+ FE-C / Bike Power).
func (b *Bridge) SetTrainerSource(ts domain.TrainerSource) {
	b.mu.Lock()
	b.trainerSource = ts
	b.mu.Unlock()
}

// SetTrainerDevice updates the active trainer device metadata and notifies subscribers.
func (b *Bridge) SetTrainerDevice(dev *domain.TrainerDevice) {
	b.mu.Lock()
	if dev != nil {
		cp := *dev
		b.trainerDev = &cp
	} else {
		b.trainerDev = nil
	}
	b.mu.Unlock()
	b.Notify()
}

// HandleTrainerReading records the latest power and cadence reading and notifies subscribers.
func (b *Bridge) HandleTrainerReading(r domain.TrainerReading) {
	b.mu.Lock()
	if r.HasPower {
		b.powerWatts = r.PowerWatts
	}
	if r.HasCadence {
		b.cadenceRPM = r.CadenceRPM
	}
	b.lastTrainerAt = r.Timestamp
	if b.lastTrainerAt.IsZero() {
		b.lastTrainerAt = time.Now()
	}
	b.mu.Unlock()
	b.Notify()
}

// SetOnDeviceSync registers a callback invoked when a device is connected or selected via the WebUI.
func (b *Bridge) SetOnDeviceSync(fn func(hr *domain.HRDevice, fan *domain.FanDevice, cfg config.Config, fanCtrl domain.FanController)) {
	b.mu.Lock()
	b.onDeviceSync = fn
	b.mu.Unlock()
}

// CancelHRStream cancels any active HR reading stream started by Bridge.ConnectHR.
func (b *Bridge) CancelHRStream() {
	b.mu.Lock()
	cancel := b.hrStreamCancel
	b.hrStreamCancel = nil
	b.hrStreamGen++
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// StartScan starts a 15-second HR, trainer, and Shelly mDNS discovery scan across all transports.
func (b *Bridge) StartScan() (State, error) {
	return b.StartScanWithTransport("all")
}

// StartScanWithTransport starts a 15-second discovery scan filtered by HR/trainer transport ("all", "ble", "ant").
func (b *Bridge) StartScanWithTransport(transport string) (State, error) {
	transport = strings.ToLower(strings.TrimSpace(transport))
	if transport != "" && transport != "all" && transport != "ble" && transport != "ant" {
		return State{}, fmt.Errorf("invalid transport %q: must be all, ble, or ant", transport)
	}

	b.mu.Lock()
	hrSource := b.hrSource
	fanDisc := b.fanDisc
	trainerSource := b.trainerSource
	if transport == "ble" {
		trainerSource = nil
	}
	if hrSource == nil && fanDisc == nil && trainerSource == nil {
		b.mu.Unlock()
		return State{}, fmt.Errorf("device discovery is not configured")
	}
	prevCancel := b.scanCancel
	b.scanGen++
	gen := b.scanGen
	scanCtx, cancel := context.WithTimeout(b.ctx, 15*time.Second)
	b.scanCancel = cancel
	b.discoveredHR = nil
	b.discoveredFan = nil
	b.discoveredTrainers = nil
	b.bleErr = ""
	b.fanErr = ""
	b.trainerErr = ""
	b.bleScanning = hrSource != nil
	b.fanScanning = fanDisc != nil
	b.trainerScanning = trainerSource != nil
	b.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}
	b.Notify()

	var bleCh <-chan domain.HRDevice
	var bleErr error
	if hrSource != nil {
		type transportScanner interface {
			ScanTransport(ctx context.Context, transport string) (<-chan domain.HRDevice, error)
		}
		if ts, ok := hrSource.(transportScanner); ok && transport != "" && transport != "all" {
			bleCh, bleErr = ts.ScanTransport(scanCtx, transport)
		} else {
			bleCh, bleErr = hrSource.Scan(scanCtx)
		}
	}

	var fanCh <-chan domain.FanDevice
	var fanErr error
	if fanDisc != nil {
		fanCh, fanErr = fanDisc.Scan(scanCtx)
	}

	var trainerCh <-chan domain.TrainerDevice
	var trainerErr error
	if trainerSource != nil {
		trainerCh, trainerErr = trainerSource.Scan(scanCtx)
	}

	b.mu.Lock()
	if b.scanGen != gen {
		b.mu.Unlock()
		cancel()
		return b.Snapshot(), nil
	}
	if bleErr != nil {
		b.bleScanning = false
		b.bleErr = bleErr.Error()
	} else if bleCh == nil {
		b.bleScanning = false
	}
	if fanErr != nil {
		b.fanScanning = false
		b.fanErr = fanErr.Error()
	} else if fanCh == nil {
		b.fanScanning = false
	}
	if trainerErr != nil {
		b.trainerScanning = false
		b.trainerErr = trainerErr.Error()
	} else if trainerCh == nil {
		b.trainerScanning = false
	}
	b.mu.Unlock()
	b.Notify()

	if bleCh != nil {
		go b.consumeBLEScan(gen, bleCh)
	}
	if fanCh != nil {
		go b.consumeFanScan(gen, fanCh)
	}
	if trainerCh != nil {
		go b.consumeTrainerScan(gen, trainerCh)
	}

	return b.Snapshot(), nil
}

func (b *Bridge) consumeBLEScan(gen uint64, ch <-chan domain.HRDevice) {
	for dev := range ch {
		b.mu.Lock()
		if b.scanGen != gen {
			b.mu.Unlock()
			return
		}
		found := false
		for i := range b.discoveredHR {
			if b.discoveredHR[i].ID == dev.ID {
				b.discoveredHR[i] = dev
				found = true
				break
			}
		}
		if !found {
			b.discoveredHR = append(b.discoveredHR, dev)
		}
		b.mu.Unlock()
		b.Notify()
	}
	b.mu.Lock()
	if b.scanGen == gen {
		b.bleScanning = false
	}
	b.mu.Unlock()
	b.Notify()
}

func (b *Bridge) consumeFanScan(gen uint64, ch <-chan domain.FanDevice) {
	for dev := range ch {
		b.mu.Lock()
		if b.scanGen != gen {
			b.mu.Unlock()
			return
		}
		found := false
		for i := range b.discoveredFan {
			if b.discoveredFan[i].ID == dev.ID {
				b.discoveredFan[i] = dev
				found = true
				break
			}
		}
		if !found {
			b.discoveredFan = append(b.discoveredFan, dev)
		}
		b.mu.Unlock()
		b.Notify()
	}
	b.mu.Lock()
	if b.scanGen == gen {
		b.fanScanning = false
	}
	b.mu.Unlock()
	b.Notify()
}

func (b *Bridge) consumeTrainerScan(gen uint64, ch <-chan domain.TrainerDevice) {
	for dev := range ch {
		b.mu.Lock()
		if b.scanGen != gen {
			b.mu.Unlock()
			return
		}
		found := false
		for i := range b.discoveredTrainers {
			if b.discoveredTrainers[i].ID == dev.ID {
				b.discoveredTrainers[i] = dev
				found = true
				break
			}
		}
		if !found {
			b.discoveredTrainers = append(b.discoveredTrainers, dev)
		}
		b.mu.Unlock()
		b.Notify()
	}
	b.mu.Lock()
	if b.scanGen == gen {
		b.trainerScanning = false
	}
	b.mu.Unlock()
	b.Notify()
}

// StopScan cancels any active discovery scan and notifies subscribers.
func (b *Bridge) StopScan() State {
	b.mu.Lock()
	cancel := b.scanCancel
	b.scanCancel = nil
	b.scanGen++
	b.bleScanning = false
	b.fanScanning = false
	b.trainerScanning = false
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	b.Notify()
	return b.Snapshot()
}

// ConnectTrainer connects to a smart trainer by ID, persists it, and streams power/cadence readings.
func (b *Bridge) ConnectTrainer(id string) (State, error) {
	if id == "" {
		return State{}, fmt.Errorf("device id is required")
	}

	b.mu.Lock()
	ts := b.trainerSource
	if ts == nil {
		b.mu.Unlock()
		return State{}, fmt.Errorf("trainer source is not configured")
	}
	dev := domain.TrainerDevice{ID: id, Name: id}
	for _, d := range b.discoveredTrainers {
		if d.ID == id {
			dev = d
			break
		}
	}
	if dev.Name == "" {
		dev.Name = dev.ID
	}
	scanCancel := b.scanCancel
	b.scanCancel = nil
	b.scanGen++
	b.bleScanning = false
	b.fanScanning = false
	b.trainerScanning = false
	prevCancel := b.trainerStreamCancel
	b.trainerStreamCancel = nil
	b.trainerStreamGen++
	streamGen := b.trainerStreamGen
	b.mu.Unlock()

	if scanCancel != nil {
		scanCancel()
	}
	if prevCancel != nil {
		prevCancel()
	}

	connCtx, cancel := context.WithCancel(b.ctx)
	ch, err := ts.Connect(connCtx, dev.ID)
	if err != nil {
		cancel()
		logging.Error("trainer connect failed", "device_id", dev.ID, "err", err)
		return State{}, fmt.Errorf("connect trainer %s: %w", dev.ID, err)
	}
	logging.Info("trainer connected", "device_id", dev.ID, "name", dev.Name)

	b.mu.Lock()
	b.trainerStreamCancel = cancel
	cp := dev
	b.trainerDev = &cp
	b.cfg.TrainerDeviceID = dev.ID
	b.cfg.TrainerDeviceName = dev.Name
	b.errMsg = ""
	b.statusMsg = fmt.Sprintf("Connected Trainer: %s", dev.Name)
	cfg := b.cfg
	cfgPath := b.cfgPath
	b.mu.Unlock()

	if cfgPath != "" {
		if err := config.Save(cfgPath, cfg); err != nil {
			return State{}, fmt.Errorf("save config: %w", err)
		}
	}

	go func() {
		for {
			select {
			case <-connCtx.Done():
				return
			case r, ok := <-ch:
				if !ok {
					b.mu.Lock()
					if b.trainerStreamGen == streamGen {
						b.statusMsg = "Trainer stream closed"
					}
					b.mu.Unlock()
					b.Notify()
					return
				}
				b.HandleTrainerReading(r)
			}
		}
	}()

	b.Notify()
	return b.Snapshot(), nil
}

// ConnectHR connects to a BLE heart rate monitor by ID, persists it, and streams readings into the control loop.
func (b *Bridge) ConnectHR(id string) (State, error) {
	if id == "" {
		return State{}, fmt.Errorf("device id is required")
	}

	b.mu.Lock()
	hrSource := b.hrSource
	if hrSource == nil {
		b.mu.Unlock()
		return State{}, fmt.Errorf("heart rate source is not configured")
	}
	dev := domain.HRDevice{ID: id, Name: id}
	for _, d := range b.discoveredHR {
		if d.ID == id {
			dev = d
			break
		}
	}
	if dev.Name == "" {
		dev.Name = dev.ID
	}
	scanCancel := b.scanCancel
	b.scanCancel = nil
	b.scanGen++
	b.bleScanning = false
	b.fanScanning = false
	prevHRCancel := b.hrStreamCancel
	b.hrStreamCancel = nil
	b.hrStreamGen++
	gen := b.hrStreamGen
	b.mu.Unlock()

	if scanCancel != nil {
		scanCancel()
	}
	if prevHRCancel != nil {
		prevHRCancel()
	}

	connCtx, cancel := context.WithCancel(b.ctx)
	ch, err := hrSource.Connect(connCtx, dev.ID)
	if err != nil {
		cancel()
		logging.Error("HR connect failed", "device_id", dev.ID, "name", dev.Name, "err", err)
		return State{}, fmt.Errorf("connect HR %s: %w", dev.ID, err)
	}
	logging.Info("HR connected", "device_id", dev.ID, "name", dev.Name)

	b.mu.Lock()
	b.hrStreamCancel = cancel
	b.lastEKGAt = time.Time{}
	cp := dev
	b.hrDev = &cp
	b.cfg.HRDeviceID = dev.ID
	b.cfg.HRDeviceName = dev.Name
	b.errMsg = ""
	b.statusMsg = fmt.Sprintf("Connected HR: %s", dev.Name)
	cfg := b.cfg
	cfgPath := b.cfgPath
	syncFn := b.onDeviceSync
	b.mu.Unlock()

	if cfgPath != "" {
		if err := config.Save(cfgPath, cfg); err != nil {
			return State{}, fmt.Errorf("save config: %w", err)
		}
	}

	go b.runHRStream(connCtx, gen, dev, ch)

	if ekgSrc, ok := hrSource.(domain.EKGSource); ok {
		ekgCh := ekgSrc.EKG()
		go func() {
			for {
				select {
				case <-connCtx.Done():
					return
				case pkt, ok := <-ekgCh:
					if !ok {
						return
					}
					b.PublishEKG(pkt)
				}
			}
		}()
	}

	if syncFn != nil {
		syncFn(&cp, nil, cfg, nil)
	}
	b.Notify()
	return b.Snapshot(), nil
}

// StartHRAutoConnect connects to dev and automatically reconnects if the BLE connection drops.
func (b *Bridge) StartHRAutoConnect(dev domain.HRDevice) {
	if dev.ID == "" {
		return
	}
	if dev.Name == "" {
		dev.Name = dev.ID
	}

	b.mu.Lock()
	hrSource := b.hrSource
	if hrSource == nil {
		b.mu.Unlock()
		return
	}
	prevCancel := b.hrStreamCancel
	connCtx, cancel := context.WithCancel(b.ctx)
	b.hrStreamCancel = cancel
	b.hrStreamGen++
	gen := b.hrStreamGen
	b.lastEKGAt = time.Time{}
	cp := dev
	b.hrDev = &cp
	b.statusMsg = fmt.Sprintf("Connecting HR: %s...", dev.Name)
	b.errMsg = ""
	b.mu.Unlock()

	if prevCancel != nil {
		prevCancel()
	}
	b.Notify()

	logging.Info("starting HR auto-connect", "device_id", dev.ID, "name", dev.Name)
	go b.reconnectHRLoop(connCtx, gen, dev)
}

// ReconnectHR triggers an immediate reconnect to the active or saved HR device.
func (b *Bridge) ReconnectHR() (State, error) {
	b.mu.RLock()
	var dev domain.HRDevice
	if b.hrDev != nil {
		dev = *b.hrDev
	} else if savedID := b.cfg.SavedHRDeviceID(); savedID != "" {
		dev = domain.HRDevice{ID: savedID, Name: b.cfg.SavedHRDeviceName()}
	}
	b.mu.RUnlock()

	if dev.ID == "" {
		return b.Snapshot(), fmt.Errorf("no HR device selected")
	}
	logging.Info("manual HR reconnect requested", "device_id", dev.ID, "name", dev.Name)
	return b.ConnectHR(dev.ID)
}

func (b *Bridge) startEKGPump(connCtx context.Context) {
	b.mu.RLock()
	hrSource := b.hrSource
	b.mu.RUnlock()
	ekgSrc, ok := hrSource.(domain.EKGSource)
	if !ok {
		return
	}
	ekgCh := ekgSrc.EKG()
	go func() {
		for {
			select {
			case <-connCtx.Done():
				return
			case pkt, ok := <-ekgCh:
				if !ok {
					return
				}
				b.PublishEKG(pkt)
			}
		}
	}()
}

func (b *Bridge) runHRStream(connCtx context.Context, gen uint64, dev domain.HRDevice, ch <-chan domain.HRReading) {
	b.startEKGPump(connCtx)
	for {
		select {
		case <-connCtx.Done():
			return
		case r, ok := <-ch:
			if !ok {
				b.mu.Lock()
				if b.hrStreamGen != gen || connCtx.Err() != nil {
					b.mu.Unlock()
					return
				}
				b.statusMsg = fmt.Sprintf("HR disconnected (%s); reconnecting...", dev.Name)
				b.mu.Unlock()
				logging.Warn("HR stream disconnected; starting reconnect loop", "device_id", dev.ID, "name", dev.Name)
				b.Notify()
				b.reconnectHRLoop(connCtx, gen, dev)
				return
			}
			if r.BatteryPct != nil {
				b.updateHRBattery(*r.BatteryPct)
			}
			b.mu.RLock()
			loop := b.loop
			ctx := b.ctx
			b.mu.RUnlock()
			if loop != nil {
				loop.HandleHR(ctx, r)
			}
			b.Notify()
		}
	}
}

func (b *Bridge) updateHRBattery(pct int) {
	if pct < 0 || pct > 100 {
		return
	}
	b.mu.Lock()
	changed := b.cfg.HRBatteryPct == nil || *b.cfg.HRBatteryPct != pct
	if changed {
		v := pct
		b.cfg.HRBatteryPct = &v
	}
	cfg := b.cfg
	cfgPath := b.cfgPath
	b.mu.Unlock()

	if changed && cfgPath != "" {
		_ = config.Save(cfgPath, cfg)
	}
}

func (b *Bridge) reconnectHRLoop(connCtx context.Context, gen uint64, dev domain.HRDevice) {
	backoff := 2 * time.Second
	const maxBackoff = 15 * time.Second

	for {
		b.mu.RLock()
		if b.hrStreamGen != gen || connCtx.Err() != nil {
			b.mu.RUnlock()
			return
		}
		hrSource := b.hrSource
		b.mu.RUnlock()
		if hrSource == nil {
			return
		}

		logging.Info("HR reconnect attempt", "device_id", dev.ID, "name", dev.Name)
		ch, err := hrSource.Connect(connCtx, dev.ID)
		if err == nil {
			b.mu.Lock()
			if b.hrStreamGen != gen || connCtx.Err() != nil {
				b.mu.Unlock()
				return
			}
			b.lastEKGAt = time.Time{}
			b.errMsg = ""
			b.statusMsg = fmt.Sprintf("Connected HR: %s", dev.Name)
			b.mu.Unlock()
			logging.Info("HR reconnected", "device_id", dev.ID, "name", dev.Name)
			b.Notify()
			b.runHRStream(connCtx, gen, dev, ch)
			return
		}

		b.mu.Lock()
		if b.hrStreamGen != gen || connCtx.Err() != nil {
			b.mu.Unlock()
			return
		}
		b.statusMsg = fmt.Sprintf("Reconnecting HR (%s) in %s...", dev.Name, backoff)
		b.errMsg = fmt.Sprintf("HR connect: %v", err)
		b.mu.Unlock()
		logging.Warn("HR reconnect failed", "device_id", dev.ID, "name", dev.Name, "retry_in", backoff.String(), "err", err)
		b.Notify()

		timer := time.NewTimer(backoff)
		select {
		case <-connCtx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

// SelectFan selects a discovered Shelly dimmer by ID, updates the control loop, and persists it.
func (b *Bridge) SelectFan(id string) (State, error) {
	if id == "" {
		return State{}, fmt.Errorf("device id is required")
	}

	b.mu.Lock()
	var dev domain.FanDevice
	found := false
	for _, d := range b.discoveredFan {
		if d.ID == id {
			dev = d
			found = true
			break
		}
	}
	if !found && b.fanDev != nil && b.fanDev.ID == id {
		dev = *b.fanDev
		found = true
	}
	if !found {
		b.mu.Unlock()
		return State{}, fmt.Errorf("fan device %q not found in discovery results", id)
	}
	factory := b.fanFactory
	parentCtx := b.ctx
	b.mu.Unlock()

	var fanCtrl domain.FanController
	if factory != nil {
		fanCtrl = factory(dev)
	}

	var leadingEdgeErr error
	if lec, ok := fanCtrl.(domain.LeadingEdgeConfigurer); ok {
		if parentCtx == nil {
			parentCtx = context.Background()
		}
		cfgCtx, cancel := context.WithTimeout(parentCtx, 5*time.Second)
		leadingEdgeErr = lec.ConfigureLeadingEdge(cfgCtx)
		cancel()
	}

	b.mu.Lock()
	cp := dev
	b.fanDev = &cp
	b.cfg.FanDeviceID = dev.ID
	b.cfg.FanDeviceName = dev.Name
	b.cfg.FanModel = dev.Model
	if dev.IP != "" {
		port := dev.Port
		if port == 0 {
			port = 80
		}
		b.cfg.FanHost = fmt.Sprintf("%s:%d", dev.IP, port)
	}
	name := dev.Name
	if name == "" {
		name = dev.ID
	}
	if leadingEdgeErr != nil {
		b.errMsg = fmt.Sprintf("Leading-edge mode warning: %v", leadingEdgeErr)
		logging.Warn("shelly leading-edge config warning", "device", name, "err", leadingEdgeErr)
	} else {
		b.errMsg = ""
	}
	b.statusMsg = fmt.Sprintf("Selected Shelly: %s", name)
	logging.Info("shelly fan selected", "device_id", dev.ID, "name", name, "host", b.cfg.FanHost)
	cfg := b.cfg
	cfgPath := b.cfgPath
	loop := b.loop
	ctx := b.ctx
	syncFn := b.onDeviceSync
	b.mu.Unlock()

	if cfgPath != "" {
		if err := config.Save(cfgPath, cfg); err != nil {
			return State{}, fmt.Errorf("save config: %w", err)
		}
	}

	if loop != nil {
		loop.SetFan(ctx, fanCtrl)
	}

	if syncFn != nil {
		syncFn(nil, &cp, cfg, fanCtrl)
	}
	b.Notify()
	return b.Snapshot(), nil
}
