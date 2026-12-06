package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeMessenger struct {
	offline bool
	sent    []string
}

func (f *fakeMessenger) close() {}
func (f *fakeMessenger) send(_ context.Context, _ string, msg string) error {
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
	alerts.observe(c, r, false)
	r.Grid = "unknown"
	alerts.observe(c, r, false)
	if len(alerts.Outbox) != 0 {
		t.Fatal("false startup or unknown alert")
	}
	r.Grid = "disconnected"
	r.SOC = &low
	r.Measured = r.Measured.Add(time.Minute)
	alerts.observe(c, r, false)
	alerts.sendNext(context.Background(), fake)
	fake.offline = false
	alerts.sendNext(context.Background(), fake)
	alerts.observe(c, r, false)
	alerts.sendNext(context.Background(), fake)
	if len(fake.sent) != 2 || !strings.Contains(fake.sent[0], "disconnected") || !strings.Contains(fake.sent[1], "battery low") {
		t.Fatal(fake.sent)
	}
	if !strings.HasSuffix(fake.sent[0], formatSolarStatus(c, r)) {
		t.Fatal("outage alert did not include the full status")
	}
	r.Grid = "connected"
	r.SOC = &recovered
	r.Measured = r.Measured.Add(time.Minute)
	alerts.observe(c, r, false)
	alerts.sendNext(context.Background(), fake)
	r.SOC = &low
	alerts.observe(c, r, false)
	alerts.sendNext(context.Background(), fake)
	if len(fake.sent) != 4 || !strings.Contains(fake.sent[2], "grid connected") || !strings.Contains(fake.sent[3], "battery low") {
		t.Fatal(fake.sent)
	}
	r.SOC = &recovered
	if !strings.HasSuffix(fake.sent[2], formatSolarStatus(c, r)) {
		t.Fatal("restoration alert did not include the full status")
	}
}

func TestAlertQueueSurvivesRestart(t *testing.T) {
	c := Config{Source: "deye", WhatsApp: &WhatsAppConfig{LowBattery: 20}}
	state := alertState{Source: alertSource(c)}
	path := filepath.Join(t.TempDir(), "session", "alerts.json")
	r := Reading{Grid: "connected", Measured: time.Now()}
	state.observe(c, r, false)
	if err := saveAlerts(path, state); err != nil {
		t.Fatal(err)
	}
	state, err := loadAlerts(path, alertSource(c))
	if err != nil {
		t.Fatal(err)
	}
	r.Grid = "disconnected"
	r.Measured = r.Measured.Add(time.Minute)
	state.observe(c, r, true)
	if len(state.Outbox) != 1 || !strings.Contains(state.Outbox[0].Text, "connected → disconnected") {
		t.Fatalf("expected a transition across restart, got %+v", state.Outbox)
	}
	id := state.Outbox[0].ID
	if err = saveAlerts(path, state); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadAlerts(path, alertSource(c))
	if err != nil || len(reloaded.Outbox) != 1 || reloaded.Outbox[0].ID != id {
		t.Fatalf("queued message changed across restart: %+v (%v)", reloaded.Outbox, err)
	}
	reloaded.observe(c, r, true)
	reloaded.observe(c, r, true)
	if len(reloaded.Outbox) != 2 || reloaded.Outbox[1].Kind != "startup" {
		t.Fatalf("expected one startup summary after repeated boots: %+v", reloaded.Outbox)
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
