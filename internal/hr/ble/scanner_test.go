package ble

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"tinygo.org/x/bluetooth"

	"github.com/bfarka/opendraft/internal/domain"
)

func TestHRStreamConcurrentSendAndClose(t *testing.T) {
	for i := 0; i < 100; i++ {
		s := newHRStream(4)
		var wg sync.WaitGroup
		for g := 0; g < 8; g++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for n := 0; n < 50; n++ {
					s.send(domain.HRReading{BPM: uint8(60 + id), Timestamp: time.Now()})
				}
			}(g)
		}

		s.close()
		s.close() // idempotent
		wg.Wait()
	}
}

func TestEmitConnectedRegistersAddressesAndDeduplicates(t *testing.T) {
	id1 := "dba1e49d-4fb3-4187-e610-77b59cc93f5d"
	id2 := "a49579d0-110b-571b-48e5-e5aff9942f15"

	src := &Source{
		addresses: make(map[string]bluetooth.Address),
		connectedFn: func(_ context.Context) []domain.HRDevice {
			return []domain.HRDevice{
				{ID: id1, Name: "TICKR FIT 4C31"},
				{ID: id1, Name: "TICKR FIT 4C31"}, // duplicate
				{ID: id2, Name: "Polar H10"},
			}
		},
	}

	out := make(chan domain.HRDevice, 4)
	seen := make(map[string]struct{})
	var seenMu sync.Mutex

	ok := src.emitConnected(context.Background(), out, seen, &seenMu)
	if !ok {
		t.Fatal("emitConnected returned false on active context")
	}
	close(out)

	var got []domain.HRDevice
	for d := range out {
		got = append(got, d)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated devices, got %d: %+v", len(got), got)
	}
	if got[0].ID != id1 || got[1].ID != id2 {
		t.Fatalf("unexpected devices: %+v", got)
	}
	if _, ok := src.addresses[id1]; !ok {
		t.Fatalf("expected address %s to be registered", id1)
	}
	if _, ok := src.addresses[id2]; !ok {
		t.Fatalf("expected address %s to be registered", id2)
	}
}

func mustTestAddress(t *testing.T, uuidStr, macStr string) bluetooth.Address {
	t.Helper()
	var addr bluetooth.Address
	addr.Set(uuidStr)
	if addr != (bluetooth.Address{}) {
		return addr
	}
	addr.Set(macStr)
	if addr == (bluetooth.Address{}) {
		t.Fatalf("failed to set bluetooth address from %q or %q", uuidStr, macStr)
	}
	return addr
}

func TestHandleDisconnectClosesMatchingActiveStream(t *testing.T) {
	addr1 := mustTestAddress(t, "dba1e49d-4fb3-4187-e610-77b59cc93f5d", "11:22:33:44:55:66")
	addr2 := mustTestAddress(t, "a49579d0-110b-571b-48e5-e5aff9942f15", "22:33:44:55:66:77")

	stream := newHRStream(4)
	src := &Source{
		addresses:     make(map[string]bluetooth.Address),
		connectedAddr: addr1,
		connectedID:   "dba1e49d-4fb3-4187-e610-77b59cc93f5d",
		activeStream:  stream,
	}

	// Non-matching address must not close the active stream.
	src.handleDisconnect(addr2, nil)
	select {
	case _, ok := <-stream.ch:
		if !ok {
			t.Fatal("stream closed for non-matching address")
		}
	default:
	}

	// Matching address must close the active stream and clear state.
	src.handleDisconnect(addr1, nil)
	select {
	case _, ok := <-stream.ch:
		if ok {
			t.Fatal("expected stream channel to be closed on matching disconnect")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for stream channel to close")
	}
	if src.activeStream != nil {
		t.Fatal("expected activeStream to be cleared after disconnect")
	}
}

func TestHandleDisconnectClosesEKGStream(t *testing.T) {
	addr := mustTestAddress(t, "dba1e49d-4fb3-4187-e610-77b59cc93f5d", "11:22:33:44:55:66")
	stream := newHRStream(4)
	ekgSt := newEKGStream(4)
	src := &Source{
		addresses:     make(map[string]bluetooth.Address),
		connectedAddr: addr,
		connectedID:   "24:AC:AC:24:F1:BD",
		activeStream:  stream,
		ekgStream:     ekgSt,
	}

	src.handleDisconnect(addr, errors.New("Not Connected"))
	select {
	case _, ok := <-ekgSt.ch:
		if ok {
			t.Fatal("expected ekgStream channel to be closed on disconnect")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for ekgStream channel to close")
	}
	if src.ekgStream != nil {
		t.Fatal("expected ekgStream to be cleared after disconnect")
	}
}

func TestIsTransientBLEConnectErr(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "not connected", err: errors.New("enable HR notifications: Not Connected"), want: true},
		{name: "disconnecting", err: errors.New("Device is disconnecting. StartNotify is not allowed."), want: true},
		{name: "operation not permitted", err: errors.New("device_confirm_passkey: Operation not permitted"), want: true},
		{name: "timeout", err: errors.New("timeout on DiscoverServices"), want: true},
		{name: "missing characteristic", err: errors.New("heart rate characteristic 0x2A37 not found"), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isTransientBLEConnectErr(tc.err); got != tc.want {
				t.Fatalf("isTransientBLEConnectErr(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestCloseRunsAgentCleanupAndClosesStreams(t *testing.T) {
	cleaned := false
	stream := newHRStream(1)
	ekgSt := newEKGStream(1)
	src := &Source{
		addresses:    make(map[string]bluetooth.Address),
		activeStream: stream,
		ekgStream:    ekgSt,
		agentCleanup: func() { cleaned = true },
	}
	if err := src.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !cleaned {
		t.Fatal("expected agent cleanup to run")
	}
	if _, ok := <-stream.ch; ok {
		t.Fatal("expected HR stream closed")
	}
	if _, ok := <-ekgSt.ch; ok {
		t.Fatal("expected EKG stream closed")
	}
}
