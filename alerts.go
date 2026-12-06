package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

type WhatsAppConfig struct {
	SessionDB  string  `json:"session_db"`
	LowBattery float64 `json:"low_battery_percent"`
}

func (c WhatsAppConfig) validate() error {
	if !filepath.IsAbs(c.SessionDB) || c.LowBattery <= 0 || c.LowBattery >= 100 {
		return errors.New("WhatsApp requires an absolute session_db path and low_battery_percent between 0 and 100")
	}
	return nil
}

type messenger interface {
	send(context.Context, string) error
	close()
}

type alertState struct {
	grid           string
	low            bool
	gridMessage    string
	batteryMessage string
}

func (a *alertState) observe(c Config, r Reading) {
	threshold := c.WhatsApp.LowBattery
	at := r.Measured.UTC().Format(time.RFC3339)
	if r.Grid == "connected" || r.Grid == "disconnected" {
		if a.grid != "" && a.grid != r.Grid {
			a.gridMessage = fmt.Sprintf("Grid %s → %s (sample %s)\n%s", a.grid, r.Grid, at, formatSolarStatus(c, r))
		}
		a.grid = r.Grid
	}
	if r.SOC != nil {
		if !a.low && *r.SOC <= threshold {
			a.low = true
			a.batteryMessage = fmt.Sprintf("PersonalSolar battery low: %.1f%% (sample %s).", *r.SOC, at)
		} else if a.low && *r.SOC >= threshold+min(2, 100-threshold) {
			a.low = false
			a.batteryMessage = ""
		}
	}
}

func (a *alertState) flush(ctx context.Context, client messenger) {
	for _, message := range []*string{&a.gridMessage, &a.batteryMessage} {
		if *message == "" {
			continue
		}
		attempt, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := client.send(attempt, *message)
		cancel()
		if err != nil {
			return
		}
		*message = ""
	}
}

func solarStatus(c Config, s *Store) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r := s.r
	if s.failure || r.Measured.IsZero() || time.Since(r.Measured) > time.Duration(c.Stale)*time.Second {
		return "PersonalSolar telemetry unavailable or stale."
	}
	return formatSolarStatus(c, r)
}

func formatSolarStatus(c Config, r Reading) string {
	label := "PersonalSolar"
	if c.Source == "deye" {
		label += " Deye"
	}
	result := fmt.Sprintf("%s — grid %s", label, r.Grid)
	if r.SOC != nil {
		result += fmt.Sprintf(", battery %.1f%%", *r.SOC)
	}
	if r.Solar != nil {
		result += fmt.Sprintf(", solar %.0f W", *r.Solar)
	}
	if r.Load != nil {
		result += fmt.Sprintf(", inverter load %.0f W", *r.Load)
	}
	if minutes, state := estimate(c, r, r.Discharge); state == "estimated" || state == "reserve_reached" {
		result += fmt.Sprintf(", %v minutes to reserve", minutes)
	}
	return result + "."
}
