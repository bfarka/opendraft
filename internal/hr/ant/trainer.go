package ant

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bfarka/opendraft/internal/domain"
)

// TrainerSource implements domain.TrainerSource for ANT+ Smart Trainers (FE-C) and Bike Power meters.
type TrainerSource struct {
	radio *Radio
}

// NewTrainerSource creates a standalone TrainerSource with its own Radio.
func NewTrainerSource() *TrainerSource {
	return &TrainerSource{radio: NewRadio()}
}

// NewTrainerSourceWithOpener creates a TrainerSource with a custom Transport opener (for testing).
func NewTrainerSourceWithOpener(open Opener) *TrainerSource {
	return &TrainerSource{radio: NewRadioWithOpener(open)}
}

// Close releases the underlying Radio.
func (s *TrainerSource) Close() error {
	if s.radio == nil {
		return nil
	}
	return s.radio.Close()
}

// Scan listens for nearby ANT+ FE-C (DeviceType 17) and Bike Power (DeviceType 11) trainers.
func (s *TrainerSource) Scan(ctx context.Context) (<-chan domain.TrainerDevice, error) {
	frames, cancelScan, err := s.radio.subscribeScan(ctx)
	if err != nil {
		return nil, err
	}

	out := make(chan domain.TrainerDevice, 16)
	go func() {
		defer close(out)
		defer cancelScan()

		go func() {
			<-ctx.Done()
			cancelScan()
		}()

		seen := make(map[string]struct{})
		for f := range frames {
			b, err := ParseTrainerBroadcast(f.Payload, 0)
			if err != nil || !b.HasExtID || b.DeviceNumber == 0 {
				continue
			}

			var kind string
			var label string
			switch b.DeviceType {
			case fecDeviceType:
				kind = "fec"
				label = fmt.Sprintf("ANT+ Trainer %d", b.DeviceNumber)
			case powerDeviceType:
				kind = "power"
				label = fmt.Sprintf("ANT+ Power %d", b.DeviceNumber)
			default:
				continue
			}

			id := fmt.Sprintf("%s:%d", kind, b.DeviceNumber)
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}

			rssi := int16(0)
			if b.HasRSSI {
				rssi = b.RSSI
			}
			dev := domain.TrainerDevice{
				ID:         id,
				Name:       label,
				RSSI:       rssi,
				Transport:  "ant",
				DeviceType: kind,
			}
			select {
			case out <- dev:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out, nil
}

// Connect pairs with a specific ANT+ trainer ("fec:<id>", "power:<id>", or "<id>" defaulting to FE-C)
// on Channel 1 and streams live power (W) and cadence (RPM) readings.
func (s *TrainerSource) Connect(ctx context.Context, deviceID string) (<-chan domain.TrainerReading, error) {
	devType := fecDeviceType
	period := fecChannelPeriod
	rawID := strings.TrimPrefix(deviceID, "ant:")

	if strings.HasPrefix(rawID, "fec:") {
		rawID = strings.TrimPrefix(rawID, "fec:")
	} else if strings.HasPrefix(rawID, "power:") {
		rawID = strings.TrimPrefix(rawID, "power:")
		devType = powerDeviceType
		period = powerChannelPeriod
	}

	num, err := strconv.ParseUint(rawID, 10, 16)
	if err != nil || num == 0 {
		return nil, fmt.Errorf("ant: invalid trainer device ID %q: must be 1..65535", deviceID)
	}

	frames, cancelCh, err := s.radio.openChannel(ctx, trainerChannel, uint16(num), devType, period)
	if err != nil {
		return nil, err
	}

	out := make(chan domain.TrainerReading, 32)
	go func() {
		defer close(out)
		defer cancelCh()

		go func() {
			<-ctx.Done()
			cancelCh()
		}()

		for f := range frames {
			b, err := ParseTrainerBroadcast(f.Payload, devType)
			if err != nil || (!b.HasPower && !b.HasCadence) {
				continue
			}
			reading := domain.TrainerReading{
				PowerWatts: b.PowerWatts,
				CadenceRPM: b.CadenceRPM,
				HasPower:   b.HasPower,
				HasCadence: b.HasCadence,
				Timestamp:  time.Now(),
			}
			select {
			case out <- reading:
			case <-ctx.Done():
				return
			}
		}
	}()

	return out, nil
}
