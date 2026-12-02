//go:build linux

package ble

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestBlueZAgentAcceptsRequests(t *testing.T) {
	a := &bluezAgent{}
	dev := "/org/bluez/hci0/dev_24_AC_AC_24_F1_BD"
	if err := a.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if pin, err := a.RequestPinCode(busPath(dev)); err != nil || pin == "" {
		t.Fatalf("RequestPinCode = %q, %v", pin, err)
	}
	if err := a.DisplayPinCode(busPath(dev), "0000"); err != nil {
		t.Fatalf("DisplayPinCode: %v", err)
	}
	if _, err := a.RequestPasskey(busPath(dev)); err != nil {
		t.Fatalf("RequestPasskey: %v", err)
	}
	if err := a.DisplayPasskey(busPath(dev), 1, 0); err != nil {
		t.Fatalf("DisplayPasskey: %v", err)
	}
	if err := a.RequestConfirmation(busPath(dev), 123456); err != nil {
		t.Fatalf("RequestConfirmation: %v", err)
	}
	if err := a.RequestAuthorization(busPath(dev)); err != nil {
		t.Fatalf("RequestAuthorization: %v", err)
	}
	if err := a.AuthorizeService(busPath(dev), "0000180d-0000-1000-8000-00805f9b34fb"); err != nil {
		t.Fatalf("AuthorizeService: %v", err)
	}
	if err := a.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
}

func TestRegisterBlueZAgentIsBestEffort(t *testing.T) {
	cleanup := registerBlueZAgent()
	if cleanup == nil {
		t.Fatal("expected non-nil cleanup")
	}
	cleanup()
}

func busPath(s string) dbus.ObjectPath { return dbus.ObjectPath(s) }
