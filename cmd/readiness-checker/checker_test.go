package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const readyJSON = `{"service":"test","status":"ready","message":"OK"}`

func TestCheckEndpoint(t *testing.T) {
	cases := []struct {
		name  string
		code  int
		body  string
		delay time.Duration
		limit int
		want  string
	}{
		{"ready", 200, readyJSON, 0, 0, ""},
		{"unavailable", 503, `{"service":"test","status":"not_ready","message":"Database connection unavailable"}`, 0, 0, "HTTP_STATUS_MISMATCH"},
		{"wrong state", 200, `{"service":"test","status":"not_ready"}`, 0, 0, "STATE_MISMATCH"},
		{"invalid JSON", 200, `{"status":`, 0, 0, "INVALID_JSON"},
		{"wrong JSON type", 200, `{"service":123,"status":"ready"}`, 0, 0, "INVALID_JSON"},
		{"missing service", 200, `{"status":"ready"}`, 0, 0, "MISSING_JSON_FIELDS"},
		{"blank state", 200, `{"service":"test","status":" "}`, 0, 0, "MISSING_JSON_FIELDS"},
		{"oversized body", 200, strings.Repeat("x", 65537), 0, 0, "BODY_TOO_LARGE"},
		{"slow response", 200, readyJSON, 80 * time.Millisecond, 10, "LATENCY_THRESHOLD_EXCEEDED"},
		{"disabled threshold", 200, readyJSON, 30 * time.Millisecond, 0, ""},
		{"functional failure first", 503, readyJSON, 30 * time.Millisecond, 1, "HTTP_STATUS_MISMATCH"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("method = %s", r.Method)
				}
				time.Sleep(tc.delay)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client := &http.Client{Timeout: 2 * time.Second}
			result := checkEndpoint(client, Endpoint{Name: "test", URL: server.URL, ExpectedStatus: 200, ExpectedState: "ready", MaxResponseTimeMS: tc.limit})
			if result.Passed != (tc.want == "") || result.ErrorType != tc.want || result.ActualStatus != tc.code {
				t.Fatalf("unexpected result: %+v; want %q", result, tc.want)
			}
			if tc.want != "" && result.Error == "" {
				t.Fatal("missing error details")
			}
			if tc.name == "unavailable" && (result.Message != "Database connection unavailable" || result.ActualState != "not_ready") {
				t.Fatalf("diagnostics lost: %+v", result)
			}
			if result.ResponseTimeMS <= 0 {
				t.Fatal("missing duration")
			}
		})
	}
}

func TestTransportFailures(t *testing.T) {
	t.Run("connection refused", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		address := s.URL
		s.Close()
		r := checkEndpoint(&http.Client{Timeout: time.Second}, Endpoint{URL: address, ExpectedStatus: 200, ExpectedState: "ready"})
		if r.Passed || r.ErrorType != "CONNECTION_ERROR" || r.ActualStatus != 0 {
			t.Fatalf("unexpected result: %+v", r)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(150 * time.Millisecond)
			fmt.Fprint(w, readyJSON)
		}))
		defer s.Close()
		r := checkEndpoint(&http.Client{Timeout: 20 * time.Millisecond}, Endpoint{URL: s.URL, ExpectedStatus: 200, ExpectedState: "ready"})
		if r.Passed || r.ErrorType != "TIMEOUT" {
			t.Fatalf("unexpected result: %+v", r)
		}
	})
	t.Run("truncated body", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "1000")
			fmt.Fprint(w, readyJSON)
		}))
		defer s.Close()
		r := checkEndpoint(&http.Client{Timeout: time.Second}, Endpoint{URL: s.URL, ExpectedStatus: 200, ExpectedState: "ready"})
		if r.Passed || r.ErrorType != "BODY_READ_ERROR" {
			t.Fatalf("unexpected result: %+v", r)
		}
	})
}
