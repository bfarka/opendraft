package ble

import (
	"errors"
	"testing"
)

func TestParseHeartRateMeasurement(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		want    uint8
		wantErr error
	}{
		{
			name: "8-bit value",
			data: []byte{0x00, 142},
			want: 142,
		},
		{
			name: "8-bit value with sensor contact unsupported bit 1 set",
			data: []byte{0x02, 142},
			want: 142,
		},
		{
			name: "8-bit value with sensor contact detected",
			data: []byte{0x06, 150},
			want: 150,
		},
		{
			name: "8-bit value with sensor contact and RR intervals",
			data: []byte{0x16, 165, 0x00, 0x01, 0x02, 0x03},
			want: 165,
		},
		{
			name: "8-bit zero bpm with sensor contact detected",
			data: []byte{0x06, 0},
			want: 0,
		},
		{
			name:    "8-bit sensor contact supported but not detected",
			data:    []byte{0x04, 72},
			wantErr: ErrNoSensorContact,
		},
		{
			name:    "16-bit sensor contact supported but not detected",
			data:    []byte{0x05, 72, 0x00},
			wantErr: ErrNoSensorContact,
		},
		{
			name: "16-bit value within uint8 range",
			data: []byte{0x01, 180, 0x00},
			want: 180,
		},
		{
			name: "16-bit value clamped to 255",
			data: []byte{0x01, 0x2C, 0x01}, // 300 bpm
			want: 255,
		},
		{
			name:    "empty payload",
			data:    nil,
			wantErr: ErrInvalidPacket,
		},
		{
			name:    "too short for 8-bit",
			data:    []byte{0x00},
			wantErr: ErrInvalidPacket,
		},
		{
			name:    "too short for 16-bit",
			data:    []byte{0x01, 0x50},
			wantErr: ErrInvalidPacket,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseHeartRateMeasurement(tc.data)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("want %d, got %d", tc.want, got)
			}
		})
	}
}
