package app

import (
	"context"
	"fmt"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
)

// FanFactory constructs a FanController for a selected FanDevice.
type FanFactory func(dev domain.FanDevice) domain.FanController

// CurveConfig holds the editable HR-to-fan curve and rolling window parameters.
type CurveConfig struct {
	MinHR         uint8 `json:"min_hr"`
	MaxHR         uint8 `json:"max_hr"`
	MinSpeed      int   `json:"min_speed"`
	MaxSpeed      int   `json:"max_speed"`
	WindowSeconds int   `json:"window_seconds"`
	Percentile    int   `json:"percentile"`
}

// ValidateCurve checks that HR, speed, window, and percentile bounds are valid.
func ValidateCurve(c CurveConfig) error {
	if c.MinHR < 40 || c.MinHR > 220 || c.MaxHR <= c.MinHR || c.MaxHR > 240 ||
		c.MinSpeed < 0 || c.MinSpeed > 100 || c.MaxSpeed < c.MinSpeed || c.MaxSpeed > 100 ||
		c.WindowSeconds < 10 || c.WindowSeconds > 600 || c.Percentile < 1 || c.Percentile > 100 {
		return fmt.Errorf("invalid curve values (BPM 40-240 with min<max, Fan 0-100%%, Window 10-600s, P 1-100%%)")
	}
	return nil
}

// ApplyCurve validates c, updates cfg, persists it to cfgPath (if non-empty),
// and applies the new mapper and rolling window settings to loop (if non-nil).
func ApplyCurve(ctx context.Context, loop *control.Loop, cfgPath string, cfg config.Config, c CurveConfig) (config.Config, error) {
	if err := ValidateCurve(c); err != nil {
		return cfg, err
	}

	next := cfg
	next.MinHR = c.MinHR
	next.MaxHR = c.MaxHR
	next.MinSpeed = c.MinSpeed
	next.MaxSpeed = c.MaxSpeed
	next.WindowSeconds = c.WindowSeconds
	next.Percentile = c.Percentile

	if cfgPath != "" {
		if err := config.Save(cfgPath, next); err != nil {
			return cfg, fmt.Errorf("save config: %w", err)
		}
	}

	if loop != nil {
		loop.SetMapper(ctx, control.LinearMapper{
			MinHR:    next.MinHR,
			MaxHR:    next.MaxHR,
			MinSpeed: next.MinSpeed,
			MaxSpeed: next.MaxSpeed,
		})
		loop.SetWindowConfig(ctx, next.WindowSeconds, next.Percentile)
	}

	return next, nil
}
