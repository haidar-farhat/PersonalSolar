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
			a.gridMessage = fmt.Sprintf("Grid %s → %s\n%s", a.grid, r.Grid, formatSolarStatus(c, r))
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
	if r.Discharge != nil {
		switch {
		case *r.Discharge < 0:
			result += fmt.Sprintf(" (charging %.0f W)", -*r.Discharge)
		case *r.Discharge > 0:
			result += fmt.Sprintf(" (discharging %.0f W)", *r.Discharge)
		default:
			result += " (idle)"
		}
	}
	if r.GridPower != nil {
		result += fmt.Sprintf(", grid power %.0f W", *r.GridPower)
	}
	if r.Solar != nil {
		result += fmt.Sprintf(", solar %.0f W", *r.Solar)
	}
	if r.Load != nil {
		result += fmt.Sprintf(", inverter load %.0f W", *r.Load)
	}
	if r.SolarToday != nil {
		result += fmt.Sprintf(", solar today %.2f kWh", *r.SolarToday)
	}
	minutes, state := estimate(c, r, r.Discharge)
	switch state {
	case "estimated":
		duration := minutes.(int)
		result += fmt.Sprintf("\nBattery ETA: ~%dh %02dm to %.0f%% reserve at current draw", duration/60, duration%60, c.Reserve)
	case "reserve_reached":
		result += fmt.Sprintf("\nBattery reserve reached (%.0f%%)", c.Reserve)
	default:
		if r.Grid == "disconnected" {
			switch {
			case c.Capacity <= 0:
				result += "\nBattery ETA unavailable until rated capacity is configured"
			case state == "not_discharging":
				result += "\nBattery ETA unavailable while the battery is not discharging"
			default:
				result += "\nBattery ETA unavailable without battery charge and draw"
			}
		}
	}
	if !r.Measured.IsZero() {
		result += fmt.Sprintf("\nSample: %s", r.Measured.UTC().Format("2006-01-02 15:04 UTC"))
	}
	return result
}
