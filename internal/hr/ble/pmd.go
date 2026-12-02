package ble

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"tinygo.org/x/bluetooth"

	"github.com/bfarka/opendraft/internal/domain"
)

const (
	// PolarPMDServiceUUIDStr is the Polar Measurement Data (PMD) GATT service UUID.
	PolarPMDServiceUUIDStr = "fb005c80-02e7-f387-1cad-8acd2d8df0c8"
	// PolarPMDControlCharUUIDStr is the PMD Control Point characteristic UUID (Write / Indicate).
	PolarPMDControlCharUUIDStr = "fb005c81-02e7-f387-1cad-8acd2d8df0c8"
	// PolarPMDDataCharUUIDStr is the PMD Data characteristic UUID (Notify).
	PolarPMDDataCharUUIDStr = "fb005c82-02e7-f387-1cad-8acd2d8df0c8"

	// PolarECGMeasurementType is the PMD measurement type byte for ECG.
	PolarECGMeasurementType = 0x00
	// PolarECGSampleRateHz is the nominal Polar H10 ECG sampling frequency.
	PolarECGSampleRateHz = 130
	// pmdHeaderLen is the 10-byte PMD data frame header (1B type + 8B timestamp + 1B frame type).
	pmdHeaderLen = 10
)

var (
	polarPMDServiceUUID     = mustParseUUID(PolarPMDServiceUUIDStr)
	polarPMDControlCharUUID = mustParseUUID(PolarPMDControlCharUUIDStr)
	polarPMDDataCharUUID    = mustParseUUID(PolarPMDDataCharUUIDStr)

	// StartECGCommand is the PMD Control Point payload to start 130 Hz, 14-bit ECG streaming:
	// 0x02 (Start) | 0x00 (ECG) | 0x00 0x01 0x82 0x00 (SampleRate=130) | 0x01 0x01 0x0E 0x00 (Resolution=14)
	StartECGCommand = []byte{0x02, 0x00, 0x00, 0x01, 0x82, 0x00, 0x01, 0x01, 0x0E, 0x00}

	// ErrInvalidPMDPacket indicates a malformed or unsupported Polar PMD data packet.
	ErrInvalidPMDPacket = errors.New("invalid polar PMD packet")
)

func mustParseUUID(s string) bluetooth.UUID {
	u, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic(fmt.Sprintf("invalid UUID %q: %v", s, err))
	}
	return u
}

// ParsePMDECGPacket decodes a Polar H10 PMD Data characteristic (FB005C82) notification
// into an EKGPacket containing microvolt (µV) samples.
//
// Packet layout:
//   - Byte 0: Measurement type (0x00 = ECG)
//   - Bytes 1..8: 64-bit little-endian sensor timestamp in nanoseconds (last sample)
//   - Byte 9: Frame type (0x00 = uncompressed 24-bit signed little-endian samples)
//   - Bytes 10..N: N/3 samples of 3-byte signed little-endian microvolt values
func ParsePMDECGPacket(data []byte, arrival time.Time) (domain.EKGPacket, error) {
	if len(data) < pmdHeaderLen {
		return domain.EKGPacket{}, fmt.Errorf("%w: length %d < %d", ErrInvalidPMDPacket, len(data), pmdHeaderLen)
	}
	if data[0] != PolarECGMeasurementType {
		return domain.EKGPacket{}, fmt.Errorf("%w: unsupported measurement type 0x%02x", ErrInvalidPMDPacket, data[0])
	}
	if data[9] != 0x00 {
		return domain.EKGPacket{}, fmt.Errorf("%w: unsupported frame type 0x%02x", ErrInvalidPMDPacket, data[9])
	}

	payload := data[pmdHeaderLen:]
	if len(payload) == 0 || len(payload)%3 != 0 {
		return domain.EKGPacket{}, fmt.Errorf("%w: invalid sample payload length %d", ErrInvalidPMDPacket, len(payload))
	}

	sensorTS := binary.LittleEndian.Uint64(data[1:9])
	count := len(payload) / 3
	samples := make([]int32, count)
	for i := 0; i < count; i++ {
		off := i * 3
		raw := uint32(payload[off]) | uint32(payload[off+1])<<8 | uint32(payload[off+2])<<16
		if raw&0x800000 != 0 {
			raw |= 0xFF000000
		}
		samples[i] = int32(raw)
	}

	return domain.EKGPacket{
		Timestamp:  arrival,
		SensorTSNs: sensorTS,
		SampleRate: PolarECGSampleRateHz,
		SamplesUV:  samples,
	}, nil
}
