package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDeyeTokenRefreshAndMapping(t *testing.T) {
	calls, tokens := 0, 0
	now := time.Now().Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Error("expected POST")
		}
		switch r.URL.Path {
		case "/v1.0/account/token":
			tokens++
			var payload map[string]string
			if json.NewDecoder(r.Body).Decode(&payload) != nil || r.URL.Query().Get("appId") != "app & test" ||
				payload["password"] != fmt.Sprintf("%x", sha256.Sum256([]byte("test"))) ||
				payload["email"] != "test@example.com" || payload["appSecret"] != "sample" {
				t.Error("wrong token request")
			}
			fmt.Fprintf(w, `{"success":true,"accessToken":"token%d","expiresIn":"3600"}`, tokens)
		case "/v1.0/device/latest":
			calls++
			var payload struct {
				DeviceList []string
				DeviceType string
			}
			if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.DeviceList) != 1 || payload.DeviceList[0] != "unit" ||
				payload.DeviceType != "INVERTER" || r.Header.Get("Authorization") != fmt.Sprintf("Bearer token%d", tokens) {
				t.Error("wrong telemetry request")
			}
			if calls == 2 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprintf(w, `{"success":true,"deviceDataList":[{"deviceSn":"unit","deviceState":1,"collectionTime":%d,"dataList":[
    {"key":"soc","unit":"%%","value":"69"},{"key":"battery","unit":"kW","value":"-0.3"},
    {"key":"solar","unit":"W","value":"1000"},{"key":"load","unit":"W","value":"NaN"},
    {"key":"grid","value":"on"},{"key":"gridPower","unit":"W","value":"0"}]}]}`, now.Unix())
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client, err := newDeye(DeyeConfig{Region: "eu", AppID: "app & test", AppSecret: "sample", Email: "test@example.com", Password: "test",
		Serial: "unit", SOCKey: "soc", BatteryKey: "battery", DischargeSign: -1, SolarKey: "solar", LoadKey: "load",
		GridKey: "grid", GridConnected: "on", GridDisconnected: "off"})
	if err != nil {
		t.Fatal(err)
	}
	client.origin = server.URL
	for i := 0; i < 2; i++ {
		reading, err := client.fetch(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if reading.Grid != "connected" || !reading.Measured.Equal(now) || reading.SOC == nil || *reading.SOC != 69 ||
			reading.Discharge == nil || *reading.Discharge != 300 || reading.Solar == nil || *reading.Solar != 1000 || reading.Load != nil {
			t.Fatalf("unexpected reading %+v", reading)
		}
	}
	client.config.GridKey = "absent"
	reading, err := client.fetch(context.Background())
	if err != nil || reading.Grid != "unknown" || calls != 4 || tokens != 2 {
		t.Fatalf("grid=%s calls=%d tokens=%d err=%v", reading.Grid, calls, tokens, err)
	}
	if _, err = validateReading(Config{Stale: 60}, reading, now.Add(61*time.Second)); err == nil {
		t.Fatal("accepted stale telemetry")
	}
}
