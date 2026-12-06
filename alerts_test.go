package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeMessenger struct {
	offline bool
	sent    []string
}

func (f *fakeMessenger) close() {}
func (f *fakeMessenger) send(_ context.Context, msg string) error {
	if f.offline {
		return errors.New("offline")
	}
	f.sent = append(f.sent, msg)
	return nil
}

func TestAlertsRetryAndRearm(t *testing.T) {
	var alerts alertState
	fake := &fakeMessenger{offline: true}
	high, low, recovered := 30.0, 19.0, 22.0
	solar := 173.0
	c := Config{Source: "deye", WhatsApp: &WhatsAppConfig{LowBattery: 20}}
	r := Reading{Grid: "connected", SOC: &high, Solar: &solar, Measured: time.Now()}
	alerts.observe(c, r)
	r.Grid = "unknown"
	alerts.observe(c, r)
	if alerts.gridMessage != "" || alerts.batteryMessage != "" {
		t.Fatal("false startup or unknown alert")
	}
	r.Grid = "disconnected"
	r.SOC = &low
	alerts.observe(c, r)
	alerts.flush(context.Background(), fake)
	fake.offline = false
	alerts.flush(context.Background(), fake)
	alerts.observe(c, r)
	alerts.flush(context.Background(), fake)
	if len(fake.sent) != 2 || !strings.Contains(fake.sent[0], "disconnected") || !strings.Contains(fake.sent[1], "battery low") {
		t.Fatal(fake.sent)
	}
	if !strings.HasSuffix(fake.sent[0], formatSolarStatus(c, r)) {
		t.Fatal("outage alert did not include the full status")
	}
	r.Grid = "connected"
	r.SOC = &recovered
	alerts.observe(c, r)
	alerts.flush(context.Background(), fake)
	r.SOC = &low
	alerts.observe(c, r)
	alerts.flush(context.Background(), fake)
	if len(fake.sent) != 4 || !strings.Contains(fake.sent[2], "grid connected") || !strings.Contains(fake.sent[3], "battery low") {
		t.Fatal(fake.sent)
	}
	r.SOC = &recovered
	if !strings.HasSuffix(fake.sent[2], formatSolarStatus(c, r)) {
		t.Fatal("restoration alert did not include the full status")
	}
}

func TestOutageStatusIncludesBatteryETA(t *testing.T) {
	soc, watts, grid, today := 60.0, 500.0, 0.0, 2.7
	r := Reading{Grid: "disconnected", SOC: &soc, Discharge: &watts, GridPower: &grid, SolarToday: &today}
	message := formatSolarStatus(Config{Capacity: 10, Reserve: 20}, r)
	for _, expected := range []string{"discharging 500 W", "grid power 0 W", "solar today 2.70 kWh", "~8h 00m to 20% reserve"} {
		if !strings.Contains(message, expected) {
			t.Errorf("missing %q in %q", expected, message)
		}
	}
}
