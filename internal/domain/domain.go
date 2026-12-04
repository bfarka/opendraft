package domain

import (
	"context"
	"time"
)

// HRDevice represents a discovered heart rate monitor (e.g., BLE or ANT+).
type HRDevice struct {
	ID        string
	Name      string
	RSSI      int16
	Transport string // "ble", "ant", or ""
}

// HRReading represents a single heart rate measurement in beats per minute.
type HRReading struct {
	BPM        uint8
	BatteryPct *int
	Timestamp  time.Time
}

// EKGPacket represents a batch of raw EKG samples (in microvolts) from a sensor
// such as the Polar H10 via the Polar Measurement Data (PMD) BLE service.
type EKGPacket struct {
	Timestamp  time.Time
	SensorTSNs uint64
	SampleRate int
	SamplesUV  []int32
}

// HeartRateSource discovers and streams live heart rate measurements.
type HeartRateSource interface {
	Scan(ctx context.Context) (<-chan HRDevice, error)
	Connect(ctx context.Context, deviceID string) (<-chan HRReading, error)
	Close() error
}

// EKGSource is an optional capability implemented by HeartRateSource providers
// that also stream raw EKG packets when a compatible sensor (e.g. Polar H10) is connected.
type EKGSource interface {
	EKG() <-chan EKGPacket
}

// EKGConnecter is a stateless extension of HeartRateSource that binds an EKG
// packet stream directly to a specific ConnectWithEKG call.
type EKGConnecter interface {
	ConnectWithEKG(ctx context.Context, deviceID string) (<-chan HRReading, <-chan EKGPacket, error)
}

// FanDevice represents a discovered controllable fan / dimmer on the network.
type FanDevice struct {
	ID        string
	Name      string
	Host      string
	IP        string
	Port      int
	Encrypted bool
	Model     string
}

// FanDiscoverer scans for controllable fan devices on the local network.
type FanDiscoverer interface {
	Scan(ctx context.Context) (<-chan FanDevice, error)
}

// FanController adjusts the speed of a fan device (0 = off, 1..100 = percentage).
type FanController interface {
	SetSpeed(ctx context.Context, percent int) error
	Off(ctx context.Context) error
	Info() FanDevice
}

// LeadingEdgeConfigurer is an optional capability for phase-cut dimmers that
// support switching to leading-edge mode to protect MOSFETs on inductive AC motor loads.
type LeadingEdgeConfigurer interface {
	ConfigureLeadingEdge(ctx context.Context) error
}

// SpeedMapper translates a heart rate (BPM) into a target fan speed percentage (0..100).
type SpeedMapper interface {
	Map(bpm uint8) int
}

// TrainerDevice represents a discovered smart trainer or power meter (e.g. ANT+ FE-C / Bike Power).
type TrainerDevice struct {
	ID         string
	Name       string
	RSSI       int16
	Transport  string // "ant", etc.
	DeviceType string // "fec" or "power"
}

// TrainerReading represents a live power and cadence measurement from a smart trainer.
type TrainerReading struct {
	PowerWatts int
	CadenceRPM int
	HasPower   bool
	HasCadence bool
	Timestamp  time.Time
}

// TrainerSource discovers and streams live power and cadence measurements from smart trainers.
type TrainerSource interface {
	Scan(ctx context.Context) (<-chan TrainerDevice, error)
	Connect(ctx context.Context, deviceID string) (<-chan TrainerReading, error)
	Close() error
}
