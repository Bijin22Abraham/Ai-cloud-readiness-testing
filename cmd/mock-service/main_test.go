package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServiceHandler(t *testing.T) {
	handler := serviceHandler("payment", "not_ready", "Database connection unavailable", http.StatusServiceUnavailable)
	t.Run("GET", func(t *testing.T) {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if w.Code != 503 || w.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("unexpected response: %v", w)
		}
		var response ServiceResponse
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Service != "payment" || response.Status != "not_ready" || response.Message != "Database connection unavailable" {
			t.Fatalf("unexpected body: %+v", response)
		}
	})
	t.Run("POST rejected", func(t *testing.T) {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodPost, "/readyz", nil))
		if w.Code != 405 || w.Header().Get("Allow") != "GET" {
			t.Fatalf("unexpected response: %v", w)
		}
	})
}
