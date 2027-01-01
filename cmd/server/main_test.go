package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SSinghNet/new-music-agg/internal/job"
)

func TestScrape(t *testing.T) {
	tests := []struct {
		name, method, target string
		startErr             error
		wantStatus           int
		wantPages            int
	}{
		{"default pages", "POST", "/scrape", nil, http.StatusAccepted, 1},
		{"custom pages", "POST", "/scrape?pages=2", nil, http.StatusAccepted, 2},
		{"most pages", "POST", "/scrape?pages=50", nil, http.StatusAccepted, 50},
		{"zero pages", "POST", "/scrape?pages=0", nil, http.StatusBadRequest, 0},
		{"too many pages", "POST", "/scrape?pages=51", nil, http.StatusBadRequest, 0},
		{"non-numeric pages", "POST", "/scrape?pages=x", nil, http.StatusBadRequest, 0},
		{"already running", "POST", "/scrape", job.ErrRunning, http.StatusConflict, 1},
		{"kafka down", "POST", "/scrape", errors.New("down"), http.StatusServiceUnavailable, 1},
		{"wrong method", "GET", "/scrape", nil, http.StatusMethodNotAllowed, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var pages int
			h := newHandler(func(p int) (string, error) {
				pages = p
				return "id", tt.startErr
			})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(tt.method, tt.target, nil))
			if w.Code != tt.wantStatus || pages != tt.wantPages {
				t.Errorf("got status %d pages %d, want %d and %d", w.Code, pages, tt.wantStatus, tt.wantPages)
			}
		})
	}
}

func TestScrapeRefusesOtherWebsites(t *testing.T) {
	tests := []struct {
		name       string
		headers    map[string]string
		wantStatus int
	}{
		{"no browser", nil, http.StatusAccepted},
		{"same origin", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://example.com"}, http.StatusAccepted},
		{"another site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"another port", map[string]string{"Sec-Fetch-Site": "same-site"}, http.StatusForbidden},
		{"another origin", map[string]string{"Origin": "https://other.test"}, http.StatusForbidden},
		{"no origin", map[string]string{"Origin": "null"}, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			started := false
			h := newHandler(func(int) (string, error) {
				started = true
				return "id", nil
			})
			r := httptest.NewRequest("POST", "/scrape", nil)
			for name, value := range tt.headers {
				r.Header.Set(name, value)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.wantStatus || started != (tt.wantStatus == http.StatusAccepted) {
				t.Errorf("got status %d, started %v, want %d", w.Code, started, tt.wantStatus)
			}
		})
	}
}
