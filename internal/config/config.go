package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/bfarka/opendraft/internal/domain"
)

// Config holds persisted device selections and HR-to-fan curve settings.
type Config struct {
	HRDeviceID            string `json:"hr_device_id,omitempty"`
	HRDeviceName          string `json:"hr_device_name,omitempty"`
	HRBatteryPct          *int   `json:"hr_battery_pct,omitempty"`
	BLEDeviceID           string `json:"ble_device_id,omitempty"`
	BLEDeviceName         string `json:"ble_device_name,omitempty"`
	TrainerDeviceID       string `json:"trainer_device_id,omitempty"`
	TrainerDeviceName     string `json:"trainer_device_name,omitempty"`
	FanDeviceID           string `json:"fan_device_id,omitempty"`
	FanDeviceName         string `json:"fan_device_name,omitempty"`
	FanHost               string `json:"fan_host,omitempty"`
	FanModel              string `json:"fan_model,omitempty"`
	MinHR                 uint8  `json:"min_hr"`
	MaxHR                 uint8  `json:"max_hr"`
	MinSpeed              int    `json:"min_speed"`
	MaxSpeed              int    `json:"max_speed"`
	WindowSeconds         int    `json:"window_seconds"`
	Percentile            int    `json:"percentile"`
	WebPort               int    `json:"web_port"`
	OTELEnabled           bool   `json:"otel_enabled"`
	OTELEndpoint          string `json:"otel_endpoint,omitempty"`
	OTELToken             string `json:"otel_token,omitempty"`
	OTELIntervalSeconds   int    `json:"otel_interval_seconds"`
	WorkoutsDir           string `json:"workouts_dir,omitempty"`
	RecoveryWindowMinutes int    `json:"recovery_window_minutes"`
}

// SavedHRDeviceID returns the persisted HR device ID, falling back to legacy BLEDeviceID.
func (c Config) SavedHRDeviceID() string {
	if c.HRDeviceID != "" {
		return c.HRDeviceID
	}
	return c.BLEDeviceID
}

// SavedHRDeviceName returns the persisted HR device name, falling back to legacy BLEDeviceName.
func (c Config) SavedHRDeviceName() string {
	if c.HRDeviceName != "" {
		return c.HRDeviceName
	}
	return c.BLEDeviceName
}

// HasSavedDevices reports whether both an HR device and a fan dimmer are saved.
func (c Config) HasSavedDevices() bool {
	return c.SavedHRDeviceID() != "" && c.FanDeviceID != "" && c.FanHost != ""
}

// SavedFanDevice reconstructs a domain.FanDevice from the persisted config fields.
func (c Config) SavedFanDevice() domain.FanDevice {
	host, portStr, err := net.SplitHostPort(c.FanHost)
	port := 80
	if err != nil {
		host = c.FanHost
	} else if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
		port = p
	}
	name := c.FanDeviceName
	if name == "" {
		name = c.FanDeviceID
	}
	return domain.FanDevice{
		ID:    c.FanDeviceID,
		Name:  name,
		IP:    host,
		Port:  port,
		Model: c.FanModel,
	}
}

// RecoveryWindow returns the activity & fan state recovery window duration,
// defaulting to 15 minutes when RecoveryWindowMinutes is unset or <= 0.
func (c Config) RecoveryWindow() time.Duration {
	m := c.RecoveryWindowMinutes
	if m <= 0 {
		m = 15
	}
	return time.Duration(m) * time.Minute
}

// Default returns a Config populated with sensible indoor cycling defaults.
func Default() Config {
	return Config{
		MinHR:                 120,
		MaxHR:                 165,
		MinSpeed:              15,
		MaxSpeed:              100,
		WindowSeconds:         120,
		Percentile:            80,
		WebPort:               8081,
		OTELEnabled:           false,
		OTELIntervalSeconds:   2,
		RecoveryWindowMinutes: 15,
	}
}

// DefaultPath returns the default configuration file path (~/.config/opendraft/config.json).
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(home, ".config", "opendraft", "config.json"), nil
}

// DefaultWorkoutsDir returns the default directory for stored workout JSONL files
// ($XDG_DATA_HOME/opendraft/workouts or ~/.local/share/opendraft/workouts).
func DefaultWorkoutsDir() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "opendraft", "workouts"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(home, ".local", "share", "opendraft", "workouts"), nil
}

// ResolveWorkoutsDir returns cfg.WorkoutsDir when set, or DefaultWorkoutsDir otherwise.
func ResolveWorkoutsDir(cfg Config) (string, error) {
	if cfg.WorkoutsDir != "" {
		return cfg.WorkoutsDir, nil
	}
	return DefaultWorkoutsDir()
}

// Load reads Config from path. If the file does not exist, it returns Default() and nil error.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %q: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %q: %w", path, err)
	}
	def := Default()
	if cfg.WindowSeconds <= 0 {
		cfg.WindowSeconds = def.WindowSeconds
	}
	if cfg.Percentile <= 0 || cfg.Percentile > 100 {
		cfg.Percentile = def.Percentile
	}
	if cfg.OTELIntervalSeconds <= 0 {
		cfg.OTELIntervalSeconds = def.OTELIntervalSeconds
	}
	if cfg.RecoveryWindowMinutes <= 0 {
		cfg.RecoveryWindowMinutes = def.RecoveryWindowMinutes
	}
	return cfg, nil
}

// Save writes cfg as indented JSON to path, creating parent directories if needed.
func Save(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir %q: %w", dir, err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config %q: %w", path, err)
	}
	return nil
}
