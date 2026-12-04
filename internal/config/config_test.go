package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadMissingReturnsDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	def := Default()
	if !reflect.DeepEqual(cfg, def) {
		t.Fatalf("expected default config %+v, got %+v", def, cfg)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	want := Config{
		BLEDeviceID:           "AA:BB:CC:DD:EE:FF",
		BLEDeviceName:         "TICKR 1234",
		FanDeviceID:           "shellydimmer2-123456",
		FanDeviceName:         "shellydimmer2-123456 (Shelly)",
		FanHost:               "192.168.1.80:80",
		FanModel:              "shelly",
		MinHR:                 120,
		MaxHR:                 165,
		MinSpeed:              15,
		MaxSpeed:              100,
		WindowSeconds:         90,
		Percentile:            85,
		WebPort:               9090,
		OTELEnabled:           true,
		OTELEndpoint:          "https://abc12345.live.dynatrace.com/api/v2/otlp",
		OTELToken:             "dt0c01.test",
		OTELIntervalSeconds:   2,
		RecoveryWindowMinutes: 20,
	}
	if err := Save(path, want); err != nil {
		t.Fatalf("Save() unexpected error: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip mismatch: want %+v, got %+v", want, got)
	}
}

func TestSavedHRDeviceFallback(t *testing.T) {
	tests := []struct {
		name     string
		cfg      Config
		wantID   string
		wantName string
		wantSave bool
	}{
		{
			name: "new hr fields take precedence",
			cfg: Config{
				HRDeviceID:    "ant:12345",
				HRDeviceName:  "ANT+ HR 12345",
				BLEDeviceID:   "AA:BB:CC:DD:EE:FF",
				BLEDeviceName: "Legacy TICKR",
				FanDeviceID:   "fan-1",
				FanHost:       "192.168.1.10:80",
			},
			wantID:   "ant:12345",
			wantName: "ANT+ HR 12345",
			wantSave: true,
		},
		{
			name: "legacy ble fields fallback",
			cfg: Config{
				BLEDeviceID:   "AA:BB:CC:DD:EE:FF",
				BLEDeviceName: "Legacy TICKR",
				FanDeviceID:   "fan-1",
				FanHost:       "192.168.1.10:80",
			},
			wantID:   "AA:BB:CC:DD:EE:FF",
			wantName: "Legacy TICKR",
			wantSave: true,
		},
		{
			name: "missing hr device",
			cfg: Config{
				FanDeviceID: "fan-1",
				FanHost:     "192.168.1.10:80",
			},
			wantID:   "",
			wantName: "",
			wantSave: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.SavedHRDeviceID(); got != tc.wantID {
				t.Errorf("SavedHRDeviceID() = %q, want %q", got, tc.wantID)
			}
			if got := tc.cfg.SavedHRDeviceName(); got != tc.wantName {
				t.Errorf("SavedHRDeviceName() = %q, want %q", got, tc.wantName)
			}
			if got := tc.cfg.HasSavedDevices(); got != tc.wantSave {
				t.Errorf("HasSavedDevices() = %v, want %v", got, tc.wantSave)
			}
		})
	}
}

func TestSavedFanDeviceAndPaths(t *testing.T) {
	tests := []struct {
		name     string
		cfg      Config
		wantIP   string
		wantPort int
		wantName string
	}{
		{
			name:     "host with explicit port",
			cfg:      Config{FanDeviceID: "fan-1", FanDeviceName: "My Fan", FanHost: "192.168.1.10:8080", FanModel: "shelly"},
			wantIP:   "192.168.1.10",
			wantPort: 8080,
			wantName: "My Fan",
		},
		{
			name:     "bare host falls back to port 80 and ID as name",
			cfg:      Config{FanDeviceID: "fan-2", FanHost: "192.168.1.11"},
			wantIP:   "192.168.1.11",
			wantPort: 80,
			wantName: "fan-2",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dev := tc.cfg.SavedFanDevice()
			if dev.IP != tc.wantIP || dev.Port != tc.wantPort || dev.Name != tc.wantName {
				t.Fatalf("SavedFanDevice() = %+v, want ip=%q port=%d name=%q", dev, tc.wantIP, tc.wantPort, tc.wantName)
			}
		})
	}

	p, err := DefaultPath()
	if err != nil || !strings.HasSuffix(p, filepath.Join(".config", "opendraft", "config.json")) {
		t.Fatalf("DefaultPath() = %q, err=%v", p, err)
	}

	customDir := filepath.Join(t.TempDir(), "workouts")
	if got, err := ResolveWorkoutsDir(Config{WorkoutsDir: customDir}); err != nil || got != customDir {
		t.Fatalf("ResolveWorkoutsDir(custom) = %q, %v", got, err)
	}

	xdg := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdg)
	if got, err := ResolveWorkoutsDir(Config{}); err != nil || got != filepath.Join(xdg, "opendraft", "workouts") {
		t.Fatalf("ResolveWorkoutsDir(XDG) = %q, %v", got, err)
	}

	t.Setenv("XDG_DATA_HOME", "")
	if got, err := DefaultWorkoutsDir(); err != nil || !strings.HasSuffix(got, filepath.Join(".local", "share", "opendraft", "workouts")) {
		t.Fatalf("DefaultWorkoutsDir() = %q, %v", got, err)
	}
}

func TestLoadNormalizationAndErrors(t *testing.T) {
	dir := t.TempDir()
	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(badJSON); err == nil {
		t.Fatalf("expected error on invalid JSON")
	}

	zeroFields := filepath.Join(dir, "zeros.json")
	if err := os.WriteFile(zeroFields, []byte(`{"window_seconds":0,"percentile":150,"otel_interval_seconds":-1,"recovery_window_minutes":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(zeroFields)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	def := Default()
	if cfg.WindowSeconds != def.WindowSeconds || cfg.Percentile != def.Percentile || cfg.OTELIntervalSeconds != def.OTELIntervalSeconds || cfg.RecoveryWindowMinutes != def.RecoveryWindowMinutes {
		t.Fatalf("expected normalized defaults, got %+v", cfg)
	}
}

func TestRecoveryWindow(t *testing.T) {
	tests := []struct {
		minutes int
		want    time.Duration
	}{
		{minutes: 0, want: 15 * time.Minute},
		{minutes: -5, want: 15 * time.Minute},
		{minutes: 30, want: 30 * time.Minute},
	}
	for _, tc := range tests {
		cfg := Config{RecoveryWindowMinutes: tc.minutes}
		if got := cfg.RecoveryWindow(); got != tc.want {
			t.Errorf("Config{RecoveryWindowMinutes: %d}.RecoveryWindow() = %v, want %v", tc.minutes, got, tc.want)
		}
	}
}
