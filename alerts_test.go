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
	r := Reading{Grid: "connected", SOC: &high, Measured: time.Now()}
	alerts.observe(r, 20)
	r.Grid = "unknown"
	alerts.observe(r, 20)
	if alerts.gridMessage != "" || alerts.batteryMessage != "" {
		t.Fatal("false startup or unknown alert")
	}
	r.Grid = "disconnected"
	r.SOC = &low
	alerts.observe(r, 20)
	alerts.flush(context.Background(), fake)
	fake.offline = false
	alerts.flush(context.Background(), fake)
	alerts.observe(r, 20)
	alerts.flush(context.Background(), fake)
	if len(fake.sent) != 2 || !strings.Contains(fake.sent[0], "disconnected") || !strings.Contains(fake.sent[1], "battery low") {
		t.Fatal(fake.sent)
	}
	r.Grid = "connected"
	r.SOC = &recovered
	alerts.observe(r, 20)
	alerts.flush(context.Background(), fake)
	r.SOC = &low
	alerts.observe(r, 20)
	alerts.flush(context.Background(), fake)
	if len(fake.sent) != 4 || !strings.Contains(fake.sent[2], "grid connected") || !strings.Contains(fake.sent[3], "battery low") {
		t.Fatal(fake.sent)
	}
}
