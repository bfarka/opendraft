package ble

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"
)

func TestParsePMDECGPacket(t *testing.T) {
	now := time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC)

	makePacket := func(measType, frameType byte, ts uint64, samples [][3]byte) []byte {
		buf := make([]byte, 10+len(samples)*3)
		buf[0] = measType
		binary.LittleEndian.PutUint64(buf[1:9], ts)
		buf[9] = frameType
		for i, s := range samples {
			copy(buf[10+i*3:], s[:])
		}
		return buf
	}

	tests := []struct {
		name        string
		data        []byte
		wantTS      uint64
		wantSamples []int32
		wantErr     bool
	}{
		{
			name: "positive and negative 24-bit samples",
			data: makePacket(0x00, 0x00, 1234567890, [][3]byte{
				{0x00, 0x00, 0x00}, // 0
				{0xE8, 0x03, 0x00}, // +1000 µV
				{0x18, 0xFC, 0xFF}, // -1000 µV
				{0xFF, 0xFF, 0x7F}, // +8388607
				{0x00, 0x00, 0x80}, // -8388608
			}),
			wantTS:      1234567890,
			wantSamples: []int32{0, 1000, -1000, 8388607, -8388608},
		},
		{
			name:    "too short",
			data:    []byte{0x00, 0x01, 0x02},
			wantErr: true,
		},
		{
			name:    "wrong measurement type",
			data:    makePacket(0x02, 0x00, 1, [][3]byte{{0x01, 0x00, 0x00}}),
			wantErr: true,
		},
		{
			name:    "unsupported compressed frame type",
			data:    makePacket(0x00, 0x80, 1, [][3]byte{{0x01, 0x00, 0x00}}),
			wantErr: true,
		},
		{
			name:    "empty sample payload",
			data:    makePacket(0x00, 0x00, 1, nil),
			wantErr: true,
		},
		{
			name:    "unaligned sample payload",
			data:    []byte{0x00, 0, 0, 0, 0, 0, 0, 0, 0, 0x00, 0x01, 0x02},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pkt, err := ParsePMDECGPacket(tc.data, now)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if !errors.Is(err, ErrInvalidPMDPacket) {
					t.Fatalf("expected ErrInvalidPMDPacket, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if pkt.Timestamp != now {
				t.Errorf("Timestamp = %v, want %v", pkt.Timestamp, now)
			}
			if pkt.SensorTSNs != tc.wantTS {
				t.Errorf("SensorTSNs = %d, want %d", pkt.SensorTSNs, tc.wantTS)
			}
			if pkt.SampleRate != PolarECGSampleRateHz {
				t.Errorf("SampleRate = %d, want %d", pkt.SampleRate, PolarECGSampleRateHz)
			}
			if len(pkt.SamplesUV) != len(tc.wantSamples) {
				t.Fatalf("SamplesUV len = %d, want %d", len(pkt.SamplesUV), len(tc.wantSamples))
			}
			for i, got := range pkt.SamplesUV {
				if got != tc.wantSamples[i] {
					t.Errorf("sample[%d] = %d, want %d", i, got, tc.wantSamples[i])
				}
			}
		})
	}
}
