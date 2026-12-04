package ble

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"

	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/logging"
	"github.com/bfarka/opendraft/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	otellog "go.opentelemetry.io/otel/log"
)

var (
	heartRateServiceUUID         = bluetooth.New16BitUUID(0x180D)
	heartRateMeasurementCharUUID = bluetooth.New16BitUUID(0x2A37)
	batteryServiceUUID           = bluetooth.New16BitUUID(0x180F)
	batteryLevelCharUUID         = bluetooth.New16BitUUID(0x2A19)
)

// Source implements domain.HeartRateSource using tinygo.org/x/bluetooth.
type Source struct {
	adapter           *bluetooth.Adapter
	connectedFn       func(context.Context) []domain.HRDevice
	telemetry         *telemetry.Manager
	connCheckInterval time.Duration

	mu            sync.Mutex
	enabled       bool
	agentCleanup  func()
	scanning      bool
	scanDone      chan struct{}
	addresses     map[string]bluetooth.Address
	connected     *bluetooth.Device
	connectedAddr bluetooth.Address
	connectedID   string
	activeStream  *hrStream
	ekgStream     *ekgStream
}

// WithTelemetry attaches an optional telemetry Manager for recording BLE RSSI and events.
func (s *Source) WithTelemetry(t *telemetry.Manager) *Source {
	s.telemetry = t
	return s
}

// NewSource creates a BLE HeartRateSource backed by the default Bluetooth adapter.
func NewSource() *Source {
	return &Source{
		adapter:           bluetooth.DefaultAdapter,
		connectedFn:       ConnectedHRDevices,
		connCheckInterval: 2 * time.Second,
		addresses:         make(map[string]bluetooth.Address),
	}
}

func (s *Source) ensureEnabled() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.enabled {
		return nil
	}
	if err := s.adapter.Enable(); err != nil {
		logging.Error("ble adapter enable failed", "err", err)
		return fmt.Errorf("enable bluetooth adapter: %w", err)
	}
	s.agentCleanup = registerBlueZAgent()
	s.adapter.SetConnectionStateHandler(func(device bluetooth.Device, state bluetooth.ConnectionState) {
		if state.Connected {
			return
		}
		s.handleDisconnect(device.Address, state.Err)
	})
	s.enabled = true
	logging.Info("ble adapter enabled")
	return nil
}

func (s *Source) handleDisconnect(addr bluetooth.Address, reason error) {
	s.mu.Lock()
	if s.activeStream == nil || s.connectedAddr != addr {
		s.mu.Unlock()
		return
	}
	stream := s.activeStream
	ekgSt := s.ekgStream
	devID := s.connectedID
	s.activeStream = nil
	s.ekgStream = nil
	s.connected = nil
	s.connectedAddr = bluetooth.Address{}
	s.connectedID = ""
	s.mu.Unlock()

	stream.close()
	if ekgSt != nil {
		ekgSt.close()
	}
	logging.Warn("ble HR disconnected", "device_id", devID, "reason", reason)
	if s.telemetry != nil {
		attrs := []attribute.KeyValue{attribute.String("ble.device.id", devID)}
		if reason != nil {
			attrs = append(attrs, attribute.String("error.message", reason.Error()))
		}
		s.telemetry.LogEvent(context.Background(), otellog.SeverityWarn, "ble_hr_disconnected", "BLE HR device disconnected", attrs...)
	}
}

func (s *Source) stopScan() {
	s.mu.Lock()
	wasScanning := s.scanning
	done := s.scanDone
	s.scanning = false
	s.mu.Unlock()
	if wasScanning {
		_ = s.adapter.StopScan()
	}
	if done != nil {
		<-done
	}
}

// Scan discovers nearby BLE devices advertising the Heart Rate Service (0x180D)
// or matching common HR strap names (e.g. TICKR) until ctx is canceled.
func (s *Source) Scan(ctx context.Context) (<-chan domain.HRDevice, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, err
	}

	s.stopScan()

	done := make(chan struct{})
	s.mu.Lock()
	s.scanning = true
	s.scanDone = done
	s.mu.Unlock()

	out := make(chan domain.HRDevice, 16)
	seen := make(map[string]struct{})
	var seenMu sync.Mutex

	go func() {
		defer close(done)
		defer close(out)
		defer func() {
			s.mu.Lock()
			s.scanning = false
			s.mu.Unlock()
		}()
		go func() {
			<-ctx.Done()
			s.stopScan()
		}()

		if !s.emitConnected(ctx, out, seen, &seenMu) {
			return
		}

		logging.Info("ble HR scan started")
		if err := s.adapter.Scan(func(_ *bluetooth.Adapter, res bluetooth.ScanResult) {
			if ctx.Err() != nil {
				return
			}
			name := res.LocalName()
			if !res.HasServiceUUID(heartRateServiceUUID) && !looksLikeHRMonitor(name) {
				return
			}
			id := res.Address.String()
			s.mu.Lock()
			s.addresses[id] = res.Address
			s.mu.Unlock()
			if s.telemetry != nil {
				s.telemetry.SetBLERSSI(res.RSSI)
				s.telemetry.LogEvent(ctx, otellog.SeverityDebug, "ble_hr_discovered", "Discovered BLE HR device",
					attribute.String("ble.device.id", id),
					attribute.String("ble.device.name", name),
					attribute.Int("ble.rssi", int(res.RSSI)),
				)
			}

			seenMu.Lock()
			_, already := seen[id]
			if !already {
				seen[id] = struct{}{}
			}
			seenMu.Unlock()
			if already {
				return
			}

			if name == "" {
				name = id
			}
			logging.Info("ble HR device discovered", "device_id", id, "name", name, "rssi", res.RSSI)
			select {
			case out <- domain.HRDevice{ID: id, Name: name, RSSI: res.RSSI}:
			case <-ctx.Done():
			}
		}); err != nil && ctx.Err() == nil {
			logging.Warn("ble HR scan error", "err", err)
		}
	}()

	return out, nil
}

// Connect connects to the given BLE device ID, subscribes to 0x2A37 notifications,
// and streams decoded HR readings until ctx is canceled, the peripheral disconnects, or Close is called.
func (s *Source) Connect(ctx context.Context, deviceID string) (<-chan domain.HRReading, error) {
	ch, _, err := s.ConnectWithEKG(ctx, deviceID)
	return ch, err
}

// ConnectWithEKG connects to the given BLE device ID and returns both the HR reading
// stream and the connection-scoped EKG packet stream (closed when not Polar PMD-capable).
func (s *Source) ConnectWithEKG(ctx context.Context, deviceID string) (<-chan domain.HRReading, <-chan domain.EKGPacket, error) {
	if err := s.ensureEnabled(); err != nil {
		return nil, nil, err
	}

	// Stop any active scan before initiating a BLE connection on macOS/Linux.
	s.stopScan()

	s.mu.Lock()
	addr, ok := s.addresses[deviceID]
	s.mu.Unlock()

	usedCached := ok
	if !ok {
		if scannedAddr, found := s.scanForDevice(ctx, deviceID, 5*time.Second); found {
			addr = scannedAddr
			usedCached = false
		} else {
			addr.Set(deviceID)
			if addr == (bluetooth.Address{}) {
				return nil, nil, fmt.Errorf("ble device %q not found in recent scan", deviceID)
			}
		}
	}

	const maxAttempts = 3
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			logging.Warn("ble HR connect retrying after transient failure", "device_id", deviceID, "attempt", attempt+1, "max_attempts", maxAttempts, "prev_err", lastErr)
			timer := time.NewTimer(600 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, nil, ctx.Err()
			case <-timer.C:
			}
			if refreshedAddr, found := s.scanForDevice(ctx, deviceID, 5*time.Second); found {
				addr = refreshedAddr
				usedCached = false
			}
		}

		ch, ekgCh, err := s.connectAttempt(ctx, deviceID, addr, usedCached, attempt+1)
		if err == nil {
			return ch, ekgCh, nil
		}
		lastErr = err
		if !isTransientBLEConnectErr(err) || ctx.Err() != nil {
			break
		}
		usedCached = true
	}

	if s.telemetry != nil {
		s.telemetry.LogEvent(ctx, otellog.SeverityWarn, "ble_hr_connect_failed", "BLE HR connect failed",
			attribute.String("ble.device.id", deviceID),
			attribute.String("error.message", lastErr.Error()),
		)
	}
	logging.Error("ble HR connect failed", "device_id", deviceID, "err", lastErr)
	return nil, nil, lastErr
}

func (s *Source) connectAttempt(ctx context.Context, deviceID string, addr bluetooth.Address, usedCached bool, attempt int) (<-chan domain.HRReading, <-chan domain.EKGPacket, error) {
	logging.Info("ble HR connecting", "device_id", deviceID, "attempt", attempt)
	dev, err := s.adapter.Connect(addr, bluetooth.ConnectionParams{
		ConnectionTimeout: bluetooth.NewDuration(10 * time.Second),
	})
	if err != nil && usedCached && ctx.Err() == nil {
		// Cached CoreBluetooth/BlueZ peripheral handle can go stale after a disconnect;
		// run a short targeted scan to refresh it and retry once.
		if refreshedAddr, found := s.scanForDevice(ctx, deviceID, 5*time.Second); found {
			dev, err = s.adapter.Connect(refreshedAddr, bluetooth.ConnectionParams{
				ConnectionTimeout: bluetooth.NewDuration(10 * time.Second),
			})
		}
	}
	if err != nil {
		return nil, nil, fmt.Errorf("connect to %s: %w", deviceID, err)
	}
	if dev.Address == (bluetooth.Address{}) {
		return nil, nil, fmt.Errorf("connect to %s: peripheral disconnected during connect", deviceID)
	}

	svcs, err := dev.DiscoverServices(nil)
	if err != nil {
		_ = dev.Disconnect()
		return nil, nil, fmt.Errorf("discover services: %w", err)
	}
	var hrSvc *bluetooth.DeviceService
	var pmdSvc *bluetooth.DeviceService
	var batSvc *bluetooth.DeviceService
	for i := range svcs {
		switch svcs[i].UUID() {
		case heartRateServiceUUID:
			hrSvc = &svcs[i]
		case polarPMDServiceUUID:
			pmdSvc = &svcs[i]
		case batteryServiceUUID:
			batSvc = &svcs[i]
		}
	}
	if hrSvc == nil {
		_ = dev.Disconnect()
		return nil, nil, fmt.Errorf("heart rate service 0x180D not found on %s", deviceID)
	}

	chars, err := hrSvc.DiscoverCharacteristics(nil)
	if err != nil {
		_ = dev.Disconnect()
		return nil, nil, fmt.Errorf("discover characteristics: %w", err)
	}
	var hrChar *bluetooth.DeviceCharacteristic
	for i := range chars {
		if chars[i].UUID() == heartRateMeasurementCharUUID {
			hrChar = &chars[i]
			break
		}
	}
	if hrChar == nil {
		_ = dev.Disconnect()
		return nil, nil, fmt.Errorf("heart rate characteristic 0x2A37 not found on %s", deviceID)
	}

	stream := newHRStream(16)

	s.mu.Lock()
	prevDev := s.connected
	prevStream := s.activeStream
	prevEKG := s.ekgStream
	ekgSt := newEKGStream(64)
	s.connected = &dev
	s.connectedAddr = dev.Address
	s.connectedID = deviceID
	s.activeStream = stream
	s.ekgStream = ekgSt
	checkInterval := s.connCheckInterval
	s.mu.Unlock()

	if prevStream != nil {
		prevStream.close()
	}
	if prevEKG != nil {
		prevEKG.close()
	}
	if prevDev != nil {
		_ = prevDev.Disconnect()
	}

	var batMu sync.Mutex
	var initialBattery *int
	var sentBattery bool
	if err := hrChar.EnableNotifications(func(buf []byte) {
		bpm, parseErr := ParseHeartRateMeasurement(buf)
		if parseErr != nil || bpm == 0 {
			return
		}
		reading := domain.HRReading{BPM: bpm, Timestamp: time.Now()}
		batMu.Lock()
		if !sentBattery && initialBattery != nil {
			sentBattery = true
			v := *initialBattery
			reading.BatteryPct = &v
		}
		batMu.Unlock()
		stream.send(reading)
	}); err != nil {
		logging.Warn("ble HR StartNotify failed", "device_id", deviceID, "attempt", attempt, "err", err)
		s.mu.Lock()
		if s.activeStream == stream {
			s.activeStream = nil
			s.ekgStream = nil
			s.connected = nil
			s.connectedAddr = bluetooth.Address{}
			s.connectedID = ""
		}
		s.mu.Unlock()
		_ = dev.Disconnect()
		stream.close()
		ekgSt.close()
		return nil, nil, fmt.Errorf("enable HR notifications: %w", err)
	}

	// Read optional Battery Service after HR notifications are active so any
	// peripheral auth/read quirk cannot block core HR streaming.
	if batSvc != nil {
		if batChars, batErr := batSvc.DiscoverCharacteristics([]bluetooth.UUID{batteryLevelCharUUID}); batErr == nil && len(batChars) > 0 {
			buf := make([]byte, 1)
			if n, rErr := batChars[0].Read(buf); rErr == nil && n >= 1 && buf[0] <= 100 {
				v := int(buf[0])
				batMu.Lock()
				initialBattery = &v
				batMu.Unlock()
			}
		}
	}

	logging.Info("ble HR connected", "device_id", deviceID)
	if s.telemetry != nil {
		s.telemetry.LogEvent(ctx, otellog.SeverityInfo, "ble_hr_connected", "BLE HR device connected",
			attribute.String("ble.device.id", deviceID),
		)
	}

	var pmdDataChar *bluetooth.DeviceCharacteristic
	if pmdSvc != nil {
		pmdDataChar = startPolarPMDEKG(pmdSvc, ekgSt)
	}
	if pmdDataChar == nil {
		ekgSt.close()
	}

	watchCtx, watchCancel := context.WithCancel(ctx)
	if checkInterval > 0 {
		go func() {
			ticker := time.NewTicker(checkInterval)
			defer ticker.Stop()
			for {
				select {
				case <-watchCtx.Done():
					return
				case <-ticker.C:
					s.mu.Lock()
					stillActive := s.activeStream == stream
					s.mu.Unlock()
					if !stillActive {
						return
					}
					connected, cErr := dev.Connected()
					if cErr != nil || !connected {
						logging.Warn("ble HR link lost", "device_id", deviceID, "connected", connected, "err", cErr)
						s.handleDisconnect(dev.Address, cErr)
						return
					}
				}
			}
		}()
	}

	go func() {
		<-ctx.Done()
		watchCancel()
		_ = hrChar.EnableNotifications(nil)
		if pmdDataChar != nil {
			_ = pmdDataChar.EnableNotifications(nil)
		}
		_ = dev.Disconnect()
		s.mu.Lock()
		if s.activeStream == stream {
			s.activeStream = nil
			s.ekgStream = nil
			s.connected = nil
			s.connectedAddr = bluetooth.Address{}
			s.connectedID = ""
		}
		s.mu.Unlock()
		stream.close()
		ekgSt.close()
	}()

	return stream.ch, ekgSt.ch, nil
}

func isTransientBLEConnectErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not connected") ||
		strings.Contains(msg, "disconnecting") ||
		strings.Contains(msg, "disconnected") ||
		strings.Contains(msg, "in progress") ||
		strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "timeout")
}

func (s *Source) scanForDevice(parent context.Context, deviceID string, timeout time.Duration) (bluetooth.Address, bool) {
	scanCtx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	ch, err := s.Scan(scanCtx)
	if err != nil {
		return bluetooth.Address{}, false
	}
	for dev := range ch {
		if dev.ID == deviceID {
			cancel()
			s.mu.Lock()
			addr, ok := s.addresses[deviceID]
			s.mu.Unlock()
			if ok {
				return addr, true
			}
		}
	}
	return bluetooth.Address{}, false
}

// EKG returns the live EKG packet channel for the active Polar H10 connection.
// If no Polar PMD-capable device is connected, the returned channel is closed.
func (s *Source) EKG() <-chan domain.EKGPacket {
	s.mu.Lock()
	st := s.ekgStream
	s.mu.Unlock()
	if st != nil {
		return st.ch
	}
	ch := make(chan domain.EKGPacket)
	close(ch)
	return ch
}

func startPolarPMDEKG(pmdSvc *bluetooth.DeviceService, ekgSt *ekgStream) *bluetooth.DeviceCharacteristic {
	chars, err := pmdSvc.DiscoverCharacteristics(nil)
	if err != nil {
		return nil
	}
	var ctrlChar, dataChar *bluetooth.DeviceCharacteristic
	for i := range chars {
		switch chars[i].UUID() {
		case polarPMDControlCharUUID:
			ctrlChar = &chars[i]
		case polarPMDDataCharUUID:
			dataChar = &chars[i]
		}
	}
	if ctrlChar == nil || dataChar == nil {
		return nil
	}
	if err := dataChar.EnableNotifications(func(buf []byte) {
		pkt, parseErr := ParsePMDECGPacket(buf, time.Now())
		if parseErr != nil {
			return
		}
		ekgSt.send(pkt)
	}); err != nil {
		return nil
	}
	// Polar H10 PMD Control Point uses indications for command responses; enabling
	// notifications is best-effort before writing the start command.
	_ = ctrlChar.EnableNotifications(func(_ []byte) {})
	if _, err := ctrlChar.Write(StartECGCommand); err != nil {
		_ = dataChar.EnableNotifications(nil)
		return nil
	}
	return dataChar
}

type hrStream struct {
	ch     chan domain.HRReading
	mu     sync.Mutex
	closed bool
}

func newHRStream(bufSize int) *hrStream {
	return &hrStream{ch: make(chan domain.HRReading, bufSize)}
}

func (s *hrStream) send(r domain.HRReading) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.ch <- r:
	default:
	}
}

func (s *hrStream) close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	s.mu.Unlock()
}

type ekgStream struct {
	ch     chan domain.EKGPacket
	mu     sync.Mutex
	closed bool
}

func newEKGStream(bufSize int) *ekgStream {
	return &ekgStream{ch: make(chan domain.EKGPacket, bufSize)}
}

func (s *ekgStream) send(p domain.EKGPacket) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	select {
	case s.ch <- p:
	default:
	}
}

func (s *ekgStream) close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	s.mu.Unlock()
}

// Close disconnects any active BLE peripheral.
func (s *Source) Close() error {
	s.mu.Lock()
	dev := s.connected
	stream := s.activeStream
	agentCleanup := s.agentCleanup
	s.connected = nil
	s.connectedAddr = bluetooth.Address{}
	s.connectedID = ""
	s.activeStream = nil
	s.agentCleanup = nil
	ekgSt := s.ekgStream
	s.ekgStream = nil
	s.mu.Unlock()
	if stream != nil {
		stream.close()
	}
	if ekgSt != nil {
		ekgSt.close()
	}
	if agentCleanup != nil {
		agentCleanup()
	}
	if dev != nil {
		return dev.Disconnect()
	}
	return nil
}

func (s *Source) emitConnected(ctx context.Context, out chan<- domain.HRDevice, seen map[string]struct{}, seenMu *sync.Mutex) bool {
	if s.connectedFn == nil {
		return true
	}
	for _, dev := range s.connectedFn(ctx) {
		if ctx.Err() != nil {
			return false
		}
		var addr bluetooth.Address
		addr.Set(dev.ID)
		s.mu.Lock()
		s.addresses[dev.ID] = addr
		s.mu.Unlock()

		seenMu.Lock()
		_, already := seen[dev.ID]
		if !already {
			seen[dev.ID] = struct{}{}
		}
		seenMu.Unlock()
		if already {
			continue
		}

		select {
		case out <- dev:
		case <-ctx.Done():
			return false
		}
	}
	return true
}

func looksLikeHRMonitor(name string) bool {
	u := strings.ToUpper(name)
	return strings.Contains(u, "TICKR") || strings.Contains(u, "POLAR") || strings.Contains(u, "HRM") || strings.Contains(u, "HEART")
}
