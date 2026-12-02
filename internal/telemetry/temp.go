package telemetry

import (
	"os"
	"strconv"
	"strings"
)

const defaultThermalZonePath = "/sys/class/thermal/thermal_zone0/temp"

// readCPUTempCelsius reads the Linux thermal zone temperature (millidegrees C)
// and returns it in degrees Celsius. Returns (0, false) if unavailable.
func readCPUTempCelsius(path string) (float64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	raw := strings.TrimSpace(string(data))
	if raw == "" {
		return 0, false
	}
	milli, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return milli / 1000.0, true
}
