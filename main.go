package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	Listen      string          `json:"listen"`
	Token       string          `json:"token"`
	Poll        int             `json:"poll_seconds"`
	Stale       int             `json:"stale_seconds"`
	Capacity    float64         `json:"capacity_kwh"`
	Reserve     float64         `json:"reserve_percent"`
	Source      string          `json:"source"`
	Deye        *DeyeConfig     `json:"deye"`
	WhatsApp    *WhatsAppConfig `json:"whatsapp"`
	SourceToken string          `json:"source_token"`
}
type Reading struct {
	Grid       string    `json:"grid"`
	SOC        *float64  `json:"soc"`
	Discharge  *float64  `json:"discharge_w"`
	Load       *float64  `json:"load_w"`
	Solar      *float64  `json:"solar_w"`
	GridPower  *float64  `json:"grid_w,omitempty"`
	SolarToday *float64  `json:"solar_today_kwh,omitempty"`
	Measured   time.Time `json:"measured_at"`
}
type Event struct {
	ID   string    `json:"id"`
	From string    `json:"from"`
	To   string    `json:"to"`
	At   time.Time `json:"detected_at"`
}
type Store struct {
	mu        sync.RWMutex
	r         Reading
	fetched   time.Time
	attempted time.Time
	failure   bool
	baseline  string
	events    []Event
	history   []Reading
}

func estimate(c Config, r Reading, watts *float64) (any, string) {
	if c.Capacity <= 0 || r.SOC == nil || watts == nil {
		return nil, "insufficient_data"
	}
	if *r.SOC <= c.Reserve {
		return 0, "reserve_reached"
	}
	if *watts <= 0 {
		return nil, "not_discharging"
	}
	return int(c.Capacity * 1000 * (*r.SOC - c.Reserve) / 100 / *watts * 60), "estimated"
}
func (s *Store) record(r Reading, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Grid != "unknown" {
		if s.baseline != "" && s.baseline != r.Grid {
			s.events = append(s.events, Event{fmt.Sprintf("%d", now.UnixNano()), s.baseline, r.Grid, now})
			if len(s.events) > 100 {
				s.events = s.events[1:]
			}
		}
		s.baseline = r.Grid
	}
	s.r = r
	s.fetched = now
	s.attempted = now
	s.failure = false
	s.history = append(s.history, r)
	if len(s.history) > 206 {
		s.history = s.history[1:]
	}
}
func fetch(ctx context.Context, c Config) (Reading, error) {
	var r Reading
	var b []byte
	var err error
	if strings.HasPrefix(c.Source, "https://") {
		req, e := http.NewRequestWithContext(ctx, "GET", c.Source, nil)
		if e != nil {
			return r, e
		}
		if c.SourceToken != "" {
			req.Header.Set("Authorization", "Bearer "+c.SourceToken)
		}
		client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}
		res, e := client.Do(req)
		if e != nil {
			return r, e
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return r, errors.New("provider HTTP error")
		}
		b, err = io.ReadAll(io.LimitReader(res.Body, 65537))
	} else {
		f, e := os.Open(c.Source)
		if e != nil {
			return r, e
		}
		defer f.Close()
		b, err = io.ReadAll(io.LimitReader(f, 65537))
	}
	if err != nil || len(b) > 65536 {
		return r, errors.New("provider read failed")
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return r, err
	}
	if r.Grid != "connected" && r.Grid != "disconnected" {
		r.Grid = "unknown"
	}
	if r.SOC != nil && (*r.SOC < 0 || *r.SOC > 100) {
		return r, errors.New("invalid SOC")
	}
	if r.Measured.IsZero() && !strings.HasPrefix(c.Source, "https://") {
		r.Measured = time.Now()
	}
	return validateReading(c, r, time.Now())
}
func validateReading(c Config, r Reading, now time.Time) (Reading, error) {
	if r.Measured.IsZero() {
		if strings.HasPrefix(c.Source, "https://") {
			return r, errors.New("missing measurement timestamp")
		}
		r.Measured = now
	}
	if now.Sub(r.Measured) > time.Duration(c.Stale)*time.Second || r.Measured.After(now.Add(time.Minute)) {
		return r, errors.New("invalid or stale measurement")
	}
	return r, nil
}
func poll(ctx context.Context, c Config, s *Store, provider func(context.Context) (Reading, error), messages messenger) {
	pollTimer := time.NewTimer(0)
	defer pollTimer.Stop()
	sendTimer := time.NewTimer(time.Hour)
	sendTimer.Stop()
	defer sendTimer.Stop()
	var sendC <-chan time.Time
	var nextSend time.Time
	var alertPath string
	var alerts alertState
	if c.WhatsApp != nil {
		alertPath = c.WhatsApp.SessionDB + ".alerts.json"
		var err error
		alerts, err = loadAlerts(alertPath, alertSource(c))
		if err != nil {
			log.Printf("Could not load queued alerts: %v", err)
		}
		s.mu.Lock()
		s.baseline = alerts.Grid
		s.mu.Unlock()
	}
	startup, dirty := true, false
	saveQueue := func() bool {
		if dirty {
			if err := saveAlerts(alertPath, alerts); err != nil {
				log.Printf("Could not save queued alerts: %v", err)
				return false
			}
			dirty = false
		}
		return true
	}
	for {
		if sendC == nil && (dirty || (messages != nil && len(alerts.Outbox) != 0)) {
			sendTimer.Reset(max(0, time.Until(nextSend)))
			sendC = sendTimer.C
		}
		select {
		case <-ctx.Done():
			return
		case <-sendC:
			sendC = nil
			nextSend = time.Now().Add(time.Minute)
			if saveQueue() && messages != nil && alerts.sendNext(ctx, messages) {
				dirty = true
				saveQueue()
				if len(alerts.Outbox) == 0 {
					nextSend = time.Time{}
				}
			}
		case started := <-pollTimer.C:
			r, err := provider(ctx)
			now := time.Now()
			interval := time.Duration(c.Poll) * time.Second
			if err == nil && r.Measured.Before(s.r.Measured) {
				err = errors.New("provider measurement moved backwards")
			}
			switch {
			case err != nil:
				s.mu.Lock()
				s.failure = true
				s.attempted = now
				s.mu.Unlock()
				if c.Source == "deye" {
					log.Printf("Deye provider unavailable: %v", err)
				} else {
					log.Print("provider unavailable")
				}
				interval = min(interval, time.Minute)
			case r.Measured.After(s.r.Measured):
				s.record(r, now)
				if c.WhatsApp != nil && alerts.observe(c, r, startup) {
					dirty = true
					saveQueue()
				}
				startup = false
			default:
				s.mu.Lock()
				s.failure = false
				s.fetched = now
				s.attempted = now
				s.mu.Unlock()
			}
			pollTimer.Reset(max(0, time.Until(started.Add(interval))))
		}
	}
}
func handler(c Config, s *Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		send := func(code int, v any) { w.WriteHeader(code); _ = json.NewEncoder(w).Encode(v) }
		if subtle.ConstantTimeCompare([]byte(q.Header.Get("Authorization")), []byte("Bearer "+c.Token)) != 1 {
			send(401, map[string]string{"error": "unauthorized"})
			return
		}
		if q.Method != "GET" {
			w.Header().Set("Allow", "GET")
			send(405, map[string]string{"error": "method not allowed"})
			return
		}
		s.mu.RLock()
		defer s.mu.RUnlock()
		stale := s.fetched.IsZero() || time.Since(s.r.Measured) > time.Duration(c.Stale)*time.Second
		if q.URL.Path == "/api/health" {
			send(200, map[string]any{"stale": stale, "provider_error": s.failure, "last_success": s.fetched, "last_attempt": s.attempted})
			return
		}
		if s.fetched.IsZero() {
			send(503, map[string]string{"error": "no readings"})
			return
		}
		r := s.r
		grid := r.Grid
		if stale || s.failure {
			grid = "unknown"
		}
		minutes, state := estimate(c, r, r.Discharge)
		if stale {
			minutes = nil
			state = "stale_data"
		}
		var data any
		switch q.URL.Path {
		case "/api/status":
			data = map[string]any{"reading": r, "grid": grid, "runtime_minutes": minutes, "estimation_status": state}
		case "/api/grid":
			data = map[string]any{"state": grid}
		case "/api/grid/events":
			data = append([]Event{}, s.events...)
		case "/api/history":
			data = s.history
		case "/api/battery", "/api/battery/estimate":
			data = map[string]any{"soc": r.SOC, "discharge_w": r.Discharge, "runtime_minutes": minutes, "estimation_status": state, "capacity_kwh": c.Capacity, "reserve_percent": c.Reserve}
		case "/api/solar":
			data = map[string]any{"production_w": r.Solar}
		case "/api/load":
			data = map[string]any{"consumption_w": r.Load}
		case "/api/simulate":
			v, e := strconv.ParseFloat(q.URL.Query().Get("watts"), 64)
			if e != nil || !(v > 0 && v <= 100000) {
				send(400, map[string]string{"error": "watts must be between 0 and 100000"})
				return
			}
			m, st := estimate(c, r, &v)
			if stale {
				m = nil
				st = "stale_data"
			}
			data = map[string]any{"runtime_minutes": m, "estimation_status": st, "watts": v}
		default:
			send(404, map[string]string{"error": "not found"})
			return
		}
		send(200, map[string]any{"data": data, "stale": stale, "provider_error": s.failure, "measured_at": r.Measured, "fetched_at": s.fetched})
	})
}
func main() {
	path := flag.String("config", "config.json", "configuration file")
	pair := flag.Bool("pair-whatsapp", false, "pair WhatsApp from a private terminal and exit")
	check := flag.Bool("check-config", false, "validate configuration and exit")
	deyeProbe := flag.Bool("deye-probe", false, "check live Deye data and list measure points")
	flag.Parse()
	b, e := os.ReadFile(*path)
	if e != nil {
		log.Fatal("cannot read config")
	}
	var c Config
	if json.Unmarshal(b, &c) != nil || c.Token == "" || c.Poll < 1 || c.Stale < c.Poll || c.Reserve < 0 || c.Reserve > 100 || c.Capacity < 0 || c.Source == "" || c.Listen == "" {
		log.Fatal("invalid config")
	}
	if *deyeProbe && c.Source != "deye" {
		log.Fatal("Deye probe requires the Deye source")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	provider := func(ctx context.Context) (Reading, error) { return fetch(ctx, c) }
	if c.Source == "deye" {
		if c.Deye == nil {
			log.Fatal("missing Deye configuration")
		}
		deye, err := newDeye(*c.Deye)
		if err != nil {
			log.Fatal(err)
		}
		if *deyeProbe {
			r, points, err := deye.latest(ctx)
			if err != nil {
				log.Fatal(err)
			}
			r, err = validateReading(c, r, time.Now())
			if err != nil {
				log.Fatal(err)
			}
			fmt.Printf("Deye sample received at %s\n", r.Measured.Format(time.RFC3339))
			for _, p := range points {
				fmt.Printf("%q: %q %q\n", p.Key, p.Value, p.Unit)
			}
			if err = json.NewEncoder(os.Stdout).Encode(r); err != nil {
				log.Fatal(err)
			}
			return
		}
		provider = func(ctx context.Context) (Reading, error) {
			r, err := deye.fetch(ctx)
			if err != nil {
				return r, err
			}
			return validateReading(c, r, time.Now())
		}
	}
	s := &Store{}
	if *pair && c.WhatsApp == nil {
		log.Fatal("missing WhatsApp configuration")
	}
	if c.WhatsApp != nil {
		if err := c.WhatsApp.validate(); err != nil {
			log.Fatal(err)
		}
	}
	if *check {
		return
	}
	var messages messenger
	if c.WhatsApp != nil {
		client, err := openWhatsApp(ctx, *c.WhatsApp, *pair, func() string { return solarStatus(c, s) })
		if *pair {
			if err != nil {
				log.Fatal(err)
			}
			return
		}
		if err != nil {
			log.Printf("WhatsApp unavailable: %v", err)
		} else {
			messages = client
			defer messages.close()
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); poll(ctx, c, s, provider, messages) }()
	defer func() { stop(); <-done }()
	srv := &http.Server{Addr: c.Listen, Handler: handler(c, s), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if e = srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
