//go:build linux

package ble

import (
	"github.com/godbus/dbus/v5"

	"github.com/bfarka/opendraft/internal/logging"
)

const (
	bluezBusName       = "org.bluez"
	bluezRootPath      = dbus.ObjectPath("/org/bluez")
	bluezAgentMgrIface = "org.bluez.AgentManager1"
	bluezAgentIface    = "org.bluez.Agent1"
	bluezAgentObjPath  = dbus.ObjectPath("/org/opendraft/ble/agent")
	bluezAgentCapNoIO  = "NoInputNoOutput"
)

type bluezAgent struct{}

func (a *bluezAgent) Release() *dbus.Error {
	return nil
}

func (a *bluezAgent) RequestPinCode(device dbus.ObjectPath) (string, *dbus.Error) {
	logging.Info("bluez agent RequestPinCode", "device", string(device))
	return "0000", nil
}

func (a *bluezAgent) DisplayPinCode(device dbus.ObjectPath, pincode string) *dbus.Error {
	return nil
}

func (a *bluezAgent) RequestPasskey(device dbus.ObjectPath) (uint32, *dbus.Error) {
	logging.Info("bluez agent RequestPasskey", "device", string(device))
	return 0, nil
}

func (a *bluezAgent) DisplayPasskey(device dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	return nil
}

func (a *bluezAgent) RequestConfirmation(device dbus.ObjectPath, passkey uint32) *dbus.Error {
	logging.Info("bluez agent RequestConfirmation auto-accepted", "device", string(device))
	return nil
}

func (a *bluezAgent) RequestAuthorization(device dbus.ObjectPath) *dbus.Error {
	logging.Info("bluez agent RequestAuthorization auto-accepted", "device", string(device))
	return nil
}

func (a *bluezAgent) AuthorizeService(device dbus.ObjectPath, uuid string) *dbus.Error {
	logging.Info("bluez agent AuthorizeService auto-accepted", "device", string(device), "uuid", uuid)
	return nil
}

func (a *bluezAgent) Cancel() *dbus.Error {
	return nil
}

// registerBlueZAgent registers a headless NoInputNoOutput org.bluez.Agent1 on
// the system D-Bus so BlueZ pairing/confirmation requests (e.g. request type 2)
// do not fail with "No agent available" in headless containers.
// Registration is best-effort and never blocks BLE startup on failure.
func registerBlueZAgent() func() {
	conn, err := dbus.SystemBus()
	if err != nil {
		logging.Warn("bluez agent skipped: system dbus unavailable", "err", err)
		return func() {}
	}

	agent := &bluezAgent{}
	if err := conn.Export(agent, bluezAgentObjPath, bluezAgentIface); err != nil {
		logging.Warn("bluez agent export failed", "err", err)
		return func() {}
	}

	mgr := conn.Object(bluezBusName, bluezRootPath)
	if call := mgr.Call(bluezAgentMgrIface+".RegisterAgent", 0, bluezAgentObjPath, bluezAgentCapNoIO); call.Err != nil {
		if dbusErr, ok := call.Err.(dbus.Error); !ok || dbusErr.Name != "org.bluez.Error.AlreadyExists" {
			logging.Warn("bluez RegisterAgent failed (continuing without agent)", "err", call.Err)
			_ = conn.Export(nil, bluezAgentObjPath, bluezAgentIface)
			return func() {}
		}
	}

	if call := mgr.Call(bluezAgentMgrIface+".RequestDefaultAgent", 0, bluezAgentObjPath); call.Err != nil {
		logging.Warn("bluez RequestDefaultAgent failed (non-fatal)", "err", call.Err)
	} else {
		logging.Info("bluez headless pairing agent registered", "capability", bluezAgentCapNoIO)
	}

	return func() {
		_ = mgr.Call(bluezAgentMgrIface+".UnregisterAgent", 0, bluezAgentObjPath).Err
		_ = conn.Export(nil, bluezAgentObjPath, bluezAgentIface)
	}
}
