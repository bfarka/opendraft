package main

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/bfarka/opendraft/internal/domain"
)

// Mock adapters for --mock mode.

type mockHRSource struct {
	mu    sync.Mutex
	ekgCh chan domain.EKGPacket
}

func (m *mockHRSource) Scan(ctx context.Context) (<-chan domain.HRDevice, error) {
	ch := make(chan domain.HRDevice, 2)
	go func() {
		defer close(ch)
		devices := []domain.HRDevice{
			{ID: "mock-tickr", Name: "TICKR Mock 42", RSSI: -52},
			{ID: "mock-polar-h10", Name: "Polar H10 Mock", RSSI: -48},
		}
		for _, d := range devices {
			select {
			case ch <- d:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

func (m *mockHRSource) Connect(ctx context.Context, deviceID string) (<-chan domain.HRReading, error) {
	ch, _, err := m.ConnectWithEKG(ctx, deviceID)
	return ch, err
}

func (m *mockHRSource) ConnectWithEKG(ctx context.Context, deviceID string) (<-chan domain.HRReading, <-chan domain.EKGPacket, error) {
	ch := make(chan domain.HRReading, 8)
	ekgCh := make(chan domain.EKGPacket, 16)
	m.mu.Lock()
	m.ekgCh = ekgCh
	m.mu.Unlock()

	if deviceID != "mock-polar-h10" {
		close(ekgCh)
	} else {
		go streamMockEKG(ctx, ekgCh)
	}

	go func() {
		defer close(ch)
		bpm := uint8(105)
		dir := int8(3)
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				ch <- domain.HRReading{BPM: bpm, Timestamp: now}
				next := int(bpm) + int(dir)
				if next >= 175 {
					dir = -3
				} else if next <= 95 {
					dir = 3
				}
				bpm = uint8(next)
			}
		}
	}()
	return ch, ekgCh, nil
}

func (m *mockHRSource) EKG() <-chan domain.EKGPacket {
	m.mu.Lock()
	ch := m.ekgCh
	m.mu.Unlock()
	if ch != nil {
		return ch
	}
	closed := make(chan domain.EKGPacket)
	close(closed)
	return closed
}

func streamMockEKG(ctx context.Context, out chan<- domain.EKGPacket) {
	defer close(out)
	const sampleRate = 130
	const batchSize = 26 // 200ms per packet
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var sampleIdx uint64
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			samples := make([]int32, batchSize)
			for i := 0; i < batchSize; i++ {
				phase := math.Mod(float64(sampleIdx)/float64(sampleRate), 0.85) / 0.85
				samples[i] = syntheticPQRST(phase)
				sampleIdx++
			}
			select {
			case out <- domain.EKGPacket{
				Timestamp:  now,
				SensorTSNs: uint64(now.UnixNano()),
				SampleRate: sampleRate,
				SamplesUV:  samples,
			}:
			default:
			}
		}
	}
}

func syntheticPQRST(phase float64) int32 {
	gauss := func(mu, sigma, amp float64) float64 {
		d := (phase - mu) / sigma
		return amp * math.Exp(-0.5*d*d)
	}
	v := gauss(0.18, 0.025, 120) +
		gauss(0.32, 0.008, -140) +
		gauss(0.35, 0.010, 1150) +
		gauss(0.38, 0.009, -260) +
		gauss(0.58, 0.045, 280)
	return int32(math.Round(v))
}

func (m *mockHRSource) Close() error { return nil }

type mockTrainerSource struct{}

func (m *mockTrainerSource) Scan(ctx context.Context) (<-chan domain.TrainerDevice, error) {
	ch := make(chan domain.TrainerDevice, 1)
	go func() {
		defer close(ch)
		select {
		case <-ctx.Done():
		case ch <- domain.TrainerDevice{ID: "fec:12345", Name: "Mock Smart Trainer", RSSI: -52, Transport: "ant", DeviceType: "fec"}:
		}
	}()
	return ch, nil
}

func (m *mockTrainerSource) Connect(ctx context.Context, _ string) (<-chan domain.TrainerReading, error) {
	ch := make(chan domain.TrainerReading, 1)
	go func() {
		defer close(ch)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for i := 0; ; i++ {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				ch <- domain.TrainerReading{
					PowerWatts: 210 + (i%20)*3,
					CadenceRPM: 88 + (i % 7),
					HasPower:   true,
					HasCadence: true,
					Timestamp:  now,
				}
			}
		}
	}()
	return ch, nil
}

func (m *mockTrainerSource) Close() error { return nil }

type mockFanDiscoverer struct{}

func (m *mockFanDiscoverer) Scan(ctx context.Context) (<-chan domain.FanDevice, error) {
	ch := make(chan domain.FanDevice, 1)
	go func() {
		defer close(ch)
		select {
		case ch <- domain.FanDevice{
			ID:    "shellydimmer2-mock01",
			Name:  "shellydimmer2-mock01 (Shelly)",
			IP:    "192.168.1.99",
			Port:  80,
			Model: "shelly",
		}:
		case <-ctx.Done():
		}
	}()
	return ch, nil
}

type mockFanController struct {
	dev domain.FanDevice
}

func (m *mockFanController) SetSpeed(_ context.Context, _ int) error { return nil }
func (m *mockFanController) Off(_ context.Context) error             { return nil }
func (m *mockFanController) Info() domain.FanDevice                  { return m.dev }
