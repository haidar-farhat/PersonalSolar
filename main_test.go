package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestEstimate(t *testing.T) {
	soc, w := 68.0, 295.0
	n, state := estimate(Config{Capacity: 5, Reserve: 20}, Reading{SOC: &soc}, &w)
	if n != 488 || state != "estimated" {
		t.Fatal(n, state)
	}
}
func TestGrid(t *testing.T) {
	s := &Store{}
	now := time.Now()
	s.record(Reading{Grid: "connected"}, now)
	s.record(Reading{Grid: "unknown"}, now)
	s.record(Reading{Grid: "connected"}, now)
	if len(s.events) != 0 {
		t.Fatal("false event")
	}
	s.record(Reading{Grid: "disconnected"}, now)
	if len(s.events) != 1 {
		t.Fatal("missing event")
	}
}
func TestAuth(t *testing.T) {
	h := handler(Config{Token: "secret"}, &Store{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/status", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	q := httptest.NewRequest("GET", "/api/status", nil)
	q.Header.Set("Authorization", "Bearer secret")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, q)
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}
