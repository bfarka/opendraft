package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
)

func TestApplyCurve(t *testing.T) {
	tests := []struct {
		name    string
		curve   CurveConfig
		wantErr bool
	}{
		{
			name: "valid curve updates config and loop",
			curve: CurveConfig{
				MinHR:         115,
				MaxHR:         175,
				MinSpeed:      20,
				MaxSpeed:      95,
				WindowSeconds: 90,
				Percentile:    85,
			},
		},
		{
			name: "min hr >= max hr fails",
			curve: CurveConfig{
				MinHR:         170,
				MaxHR:         170,
				MinSpeed:      20,
				MaxSpeed:      95,
				WindowSeconds: 90,
				Percentile:    85,
			},
			wantErr: true,
		},
		{
			name: "window out of range fails",
			curve: CurveConfig{
				MinHR:         115,
				MaxHR:         175,
				MinSpeed:      20,
				MaxSpeed:      95,
				WindowSeconds: 5,
				Percentile:    85,
			},
			wantErr: true,
		},
		{
			name: "percentile out of range fails",
			curve: CurveConfig{
				MinHR:         115,
				MaxHR:         175,
				MinSpeed:      20,
				MaxSpeed:      95,
				WindowSeconds: 60,
				Percentile:    101,
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfgPath := filepath.Join(t.TempDir(), "config.json")
			orig := config.Default()
			loop := control.NewLoop(control.LinearMapper{
				MinHR:    orig.MinHR,
				MaxHR:    orig.MaxHR,
				MinSpeed: orig.MinSpeed,
				MaxSpeed: orig.MaxSpeed,
			}, nil)
			defer loop.Close()

			got, err := ApplyCurve(context.Background(), loop, cfgPath, orig, tc.curve)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("ApplyCurve() error: %v", err)
			}
			if got.MinHR != tc.curve.MinHR || got.MaxHR != tc.curve.MaxHR ||
				got.MinSpeed != tc.curve.MinSpeed || got.MaxSpeed != tc.curve.MaxSpeed ||
				got.WindowSeconds != tc.curve.WindowSeconds || got.Percentile != tc.curve.Percentile {
				t.Fatalf("got cfg %+v, want %+v", got, tc.curve)
			}

			snap := loop.State()
			if snap.WindowSeconds != tc.curve.WindowSeconds || snap.Percentile != tc.curve.Percentile {
				t.Fatalf("loop window/percentile = (%d, %d), want (%d, %d)",
					snap.WindowSeconds, snap.Percentile, tc.curve.WindowSeconds, tc.curve.Percentile)
			}

			loaded, err := config.Load(cfgPath)
			if err != nil {
				t.Fatalf("config.Load() error: %v", err)
			}
			if loaded.MinHR != tc.curve.MinHR || loaded.WindowSeconds != tc.curve.WindowSeconds {
				t.Fatalf("persisted cfg = %+v, want %+v", loaded, got)
			}
		})
	}
}
