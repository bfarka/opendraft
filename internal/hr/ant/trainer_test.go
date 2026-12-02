package ant

import (
	"context"
	"testing"
	"time"
)

func TestTrainerSourceScanAndConnect(t *testing.T) {
	t.Run("scan discovers FE-C and Bike Power trainers", func(t *testing.T) {
		tr := newMockTransport()
		ts := NewTrainerSourceWithOpener(func(_ context.Context) (Transport, error) {
			return tr, nil
		})
		defer func() { _ = ts.Close() }()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		ch, err := ts.Scan(ctx)
		if err != nil {
			t.Fatalf("Scan() error: %v", err)
		}

		fecFrame := EncodeFrame(msgBroadcastData,
			0x00, 0x19, 0x01, 90, 0, 0, 0xC8, 0x00, 0,
			0xC0, 0x39, 0x30, fecDeviceType, 0x01, 0x10, 0xC6, 0x00, // Dev 12345, FE-C
		)
		pwrFrame := EncodeFrame(msgBroadcastData,
			0x00, 0x10, 0x01, 0xFF, 85, 0, 0, 0xE0, 0x00,
			0xC0, 0x2A, 0x00, powerDeviceType, 0x01, 0x10, 0xC0, 0x00, // Dev 42, Power
		)
		hrmFrame := EncodeFrame(msgBroadcastData,
			0x00, 0, 0, 0, 0, 0, 0, 0, 140,
			0x80, 0x01, 0x00, hrmDeviceType, 0x01, // HRM should be ignored by trainer scan
		)

		tr.pushFrame(hrmFrame)
		tr.pushFrame(fecFrame)
		tr.pushFrame(pwrFrame)

		got := make(map[string]string)
		for len(got) < 2 {
			select {
			case d := <-ch:
				got[d.ID] = d.DeviceType
			case <-ctx.Done():
				t.Fatalf("timed out waiting for trainers, got %+v", got)
			}
		}
		if got["fec:12345"] != "fec" || got["power:42"] != "power" {
			t.Fatalf("unexpected trainer map: %+v", got)
		}
	})

	t.Run("radio multiplexes HR on channel 0 and FE-C trainer on channel 1", func(t *testing.T) {
		tr := newMockTransport()
		radio := NewRadioWithOpener(func(_ context.Context) (Transport, error) {
			return tr, nil
		})
		defer func() { _ = radio.Close() }()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		hrCh, err := radio.HRSource().Connect(ctx, "111")
		if err != nil {
			t.Fatalf("HR Connect() error: %v", err)
		}
		trCh, err := radio.TrainerSource().Connect(ctx, "fec:222")
		if err != nil {
			t.Fatalf("Trainer Connect() error: %v", err)
		}

		// Channel 0 = HR 148 bpm; Channel 1 = FE-C 275W @ 94 rpm
		tr.pushFrame(EncodeFrame(msgBroadcastData, 0x00, 0, 0, 0, 0, 0, 0, 0, 148))
		tr.pushFrame(EncodeFrame(msgBroadcastData, 0x01, 0x19, 0x02, 94, 0, 0, 0x13, 0x01, 0))

		select {
		case hr := <-hrCh:
			if hr.BPM != 148 {
				t.Fatalf("expected BPM 148, got %d", hr.BPM)
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for HR reading")
		}

		select {
		case r := <-trCh:
			if !r.HasPower || r.PowerWatts != 275 || !r.HasCadence || r.CadenceRPM != 94 {
				t.Fatalf("unexpected TrainerReading: %+v", r)
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for Trainer reading")
		}
	})
}
