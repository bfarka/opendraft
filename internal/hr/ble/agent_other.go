//go:build !linux

package ble

func registerBlueZAgent() func() {
	return func() {}
}
