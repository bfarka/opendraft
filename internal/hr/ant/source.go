package ant

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/bfarka/opendraft/internal/domain"
)

// Source implements domain.HeartRateSource for ANT+ USB sticks.
type Source struct {
	radio *Radio
}

// NewSource creates an ANT+ HeartRateSource backed by the default Linux usbfs opener.
func NewSource() *Source {
	return &Source{radio: NewRadio()}
}

// NewSourceWithOpener creates an ANT+ HeartRateSource with a custom Transport opener (useful for testing).
func NewSourceWithOpener(open Opener) *Source {
	return &Source{radio: NewRadioWithOpener(open)}
}

// Close releases any active ANT+ USB transport.
func (s *Source) Close() error {
	if s.radio == nil {
		return nil
	}
	return s.radio.Close()
}

// Scan opens the ANT+ USB stick in continuous Rx scan mode and emits discovered ANT+ HR monitors.
func (s *Source) Scan(ctx context.Context) (<-chan domain.HRDevice, error) {
	frames, cancelScan, err := s.radio.subscribeScan(ctx)
	if err != nil {
		return nil, err
	}

	out := make(chan domain.HRDevice, 16)
	go func() {
		defer close(out)
		defer cancelScan()

		go func() {
			<-ctx.Done()
			cancelScan()
		}()

		seen := make(map[uint16]struct{})
		for f := range frames {
			b, err := ParseHRBroadcast(f.Payload)
			if err != nil || !b.HasExtID || b.DeviceNumber == 0 {
				continue
			}
			if b.DeviceType != 0 && b.DeviceType != hrmDeviceType {
				continue
			}
			if _, ok := seen[b.DeviceNumber]; ok {
				continue
			}
			seen[b.DeviceNumber] = struct{}{}

			rssi := int16(0)
			if b.HasRSSI {
				rssi = b.RSSI
			}
			dev := domain.HRDevice{
				ID:        strconv.Itoa(int(b.DeviceNumber)),
				Name:      fmt.Sprintf("ANT+ HR %d", b.DeviceNumber),
				RSSI:      rssi,
				Transport: "ant",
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

// Connect pairs with a specific ANT+ HR monitor (16-bit device number) and streams live BPM readings.
func (s *Source) Connect(ctx context.Context, deviceID string) (<-chan domain.HRReading, error) {
	num, err := strconv.ParseUint(deviceID, 10, 16)
	if err != nil || num == 0 {
		return nil, fmt.Errorf("ant: invalid HR device ID %q: must be 1..65535", deviceID)
	}

	frames, cancelCh, err := s.radio.openChannel(ctx, hrChannel, uint16(num), hrmDeviceType, hrmChannelPeriod)
	if err != nil {
		return nil, err
	}

	out := make(chan domain.HRReading, 32)
	go func() {
		defer close(out)
		defer cancelCh()

		go func() {
			<-ctx.Done()
			cancelCh()
		}()

		for f := range frames {
			b, err := ParseHRBroadcast(f.Payload)
			if err != nil || b.BPM == 0 {
				continue
			}
			reading := domain.HRReading{BPM: b.BPM, Timestamp: time.Now()}
			if b.HasBattery {
				pct := b.BatteryPct
				reading.BatteryPct = &pct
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

func readFrames(ctx context.Context, r io.Reader, onFrame func(Frame)) {
	var dec FrameDecoder
	buf := make([]byte, 256)
	for {
		if ctx.Err() != nil {
			return
		}
		n, err := r.Read(buf)
		if n > 0 {
			for _, f := range dec.Feed(buf[:n]) {
				onFrame(f)
			}
		}
		if err != nil {
			return
		}
	}
}
