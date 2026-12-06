package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type DeyeConfig struct {
	Region           string `json:"region"`
	AppID            string `json:"app_id"`
	AppSecret        string `json:"app_secret"`
	Email            string `json:"email"`
	Password         string `json:"password"`
	Serial           string `json:"device_sn"`
	SOCKey           string `json:"soc_key"`
	SolarKey         string `json:"solar_key"`
	GridPowerKey     string `json:"grid_power_key"`
	SolarTodayKey    string `json:"solar_today_key"`
	LoadKey          string `json:"load_key"`
	BatteryKey       string `json:"battery_power_key"`
	DischargeSign    int    `json:"discharge_sign"`
	GridKey          string `json:"grid_key"`
	GridConnected    string `json:"grid_connected"`
	GridDisconnected string `json:"grid_disconnected"`
}

type deyeClient struct {
	config  DeyeConfig
	origin  string
	http    *http.Client
	token   string
	expires time.Time
}

func newDeye(c DeyeConfig) (*deyeClient, error) {
	origins := map[string]string{"eu": "https://eu1-developer.deyecloud.com", "us": "https://us1-developer.deyecloud.com"}
	origin := origins[c.Region]
	if origin == "" || c.AppID == "" || c.AppSecret == "" || c.Email == "" || c.Password == "" || c.Serial == "" {
		return nil, errors.New("Deye requires region (eu or us), app credentials, email, password and inverter serial")
	}
	if c.GridKey != "" && c.GridConnected == c.GridDisconnected {
		return nil, errors.New("Deye grid mapping requires at least one distinct state value")
	}
	if c.BatteryKey != "" && c.DischargeSign != 1 && c.DischargeSign != -1 {
		return nil, errors.New("Deye battery mapping requires discharge_sign of 1 or -1")
	}
	return &deyeClient{config: c, origin: origin, http: &http.Client{
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (d *deyeClient) post(ctx context.Context, path, token string, payload, output any) (int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.origin+path, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("invalid Deye request")
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := d.http.Do(req)
	if err != nil {
		return 0, errors.New("Deye connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, fmt.Errorf("Deye HTTP %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 262145))
	if err != nil || len(raw) > 262144 || json.Unmarshal(raw, output) != nil {
		return res.StatusCode, errors.New("invalid Deye response")
	}
	return res.StatusCode, nil
}

func (d *deyeClient) authenticate(ctx context.Context) error {
	c := d.config
	var reply struct {
		Success     bool
		AccessToken string
		ExpiresIn   json.RawMessage
	}
	_, err := d.post(ctx, "/v1.0/account/token?appId="+url.QueryEscape(c.AppID), "", map[string]string{
		"appSecret": c.AppSecret, "email": c.Email, "password": fmt.Sprintf("%x", sha256.Sum256([]byte(c.Password))),
	}, &reply)
	if err != nil {
		return err
	}
	seconds, err := strconv.ParseInt(strings.Trim(string(reply.ExpiresIn), "\""), 10, 32)
	if !reply.Success || reply.AccessToken == "" || err != nil || seconds <= 0 {
		return errors.New("Deye token rejected or missing expiry")
	}
	ttl := time.Duration(seconds) * time.Second
	d.token = reply.AccessToken
	d.expires = time.Now().Add(ttl - min(ttl/10, time.Minute))
	return nil
}

type deyePoint struct{ Key, Unit, Value string }

func deyeNumber(points map[string]deyePoint, key string, power bool) *float64 {
	p, ok := points[key]
	if key == "" || !ok {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(p.Value), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	if power {
		switch strings.ToLower(strings.TrimSpace(p.Unit)) {
		case "w":
		case "kw":
			v *= 1000
		default:
			return nil
		}
		if math.IsInf(v, 0) {
			return nil
		}
	} else if v < 0 || v > 100 || (p.Unit != "%" && p.Unit != "") {
		return nil
	}
	return &v
}

func (d *deyeClient) fetch(ctx context.Context) (Reading, error) {
	r, _, err := d.latest(ctx)
	return r, err
}

func (d *deyeClient) latest(ctx context.Context) (Reading, []deyePoint, error) {
	c := d.config
	for attempt := 0; attempt < 2; attempt++ {
		if d.token == "" || time.Now().After(d.expires) {
			if err := d.authenticate(ctx); err != nil {
				return Reading{}, nil, err
			}
		}
		var reply struct {
			Success        bool
			DeviceDataList []struct {
				DeviceSn       string
				DeviceState    int
				CollectionTime int64
				DataList       []deyePoint
			}
		}
		status, err := d.post(ctx, "/v1.0/device/latest", d.token, map[string]any{
			"deviceList": []string{c.Serial}, "deviceType": "INVERTER",
		}, &reply)
		if status == http.StatusUnauthorized {
			d.token = ""
			continue
		}
		if err != nil {
			return Reading{}, nil, err
		}
		if !reply.Success {
			return Reading{}, nil, errors.New("Deye latest request rejected")
		}
		for _, device := range reply.DeviceDataList {
			if device.DeviceSn != c.Serial {
				continue
			}
			if device.CollectionTime <= 0 || (device.DeviceState != 1 && device.DeviceState != 2) {
				break
			}
			points := make(map[string]deyePoint, len(device.DataList))
			for _, point := range device.DataList {
				points[point.Key] = point
			}
			r := Reading{Grid: "unknown", Measured: time.Unix(device.CollectionTime, 0).UTC(),
				SOC: deyeNumber(points, c.SOCKey, false), Solar: deyeNumber(points, c.SolarKey, true),
				Load: deyeNumber(points, c.LoadKey, true), Discharge: deyeNumber(points, c.BatteryKey, true)}
			r.GridPower = deyeNumber(points, c.GridPowerKey, true)
			if point, ok := points[c.SolarTodayKey]; c.SolarTodayKey != "" && ok && strings.EqualFold(strings.TrimSpace(point.Unit), "kWh") {
				if value, err := strconv.ParseFloat(strings.TrimSpace(point.Value), 64); err == nil && value >= 0 && !math.IsInf(value, 0) {
					r.SolarToday = &value
				}
			}
			if r.Discharge != nil {
				*r.Discharge *= float64(c.DischargeSign)
			}
			if point, ok := points[c.GridKey]; c.GridKey != "" && ok && point.Value != "" {
				switch point.Value {
				case c.GridConnected:
					r.Grid = "connected"
				case c.GridDisconnected:
					r.Grid = "disconnected"
				}
			}
			return r, device.DataList, nil
		}
		return Reading{}, nil, errors.New("Deye inverter telemetry unavailable")
	}
	return Reading{}, nil, errors.New("Deye authorization failed")
}
