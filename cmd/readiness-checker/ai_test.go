package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func aiConfigForTest(address string) AIConfig {
	return AIConfig{Enabled: true, Provider: "ollama", Model: "llama3.2:1b", BaseURL: address, TimeoutSeconds: 1}
}
func aiFailureForTest() TestResult {
	return TestResult{Name: "SECRET_NAME", URL: "http://example.test/?token=SECRET_TOKEN", ExpectedStatus: 200, ActualStatus: 503, ExpectedState: "ready", ActualState: "not_ready", Message: "Database connection unavailable", Error: "SECRET_ERROR", ErrorType: "HTTP_STATUS_MISMATCH"}
}

func TestAIAnalysis(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want string
	}{
		{"structured_success", 200, `{"done":true,"response":"{\"summary\":\"Check 1 failed\",\"possible_causes\":[\"Database unavailable\"],\"suggested_actions\":[\"Inspect logs\"]}"}`, "completed"},
		{"model_missing", 404, `{"error":"model not found"}`, "unavailable"},
		{"malformed_envelope", 200, `not JSON`, "unavailable"},
		{"invalid_model_output", 200, `{"done":true,"response":"{}"}`, "unavailable"},
		{"incomplete", 200, `{"done":false,"response":"{}"}`, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/api/generate" {
					t.Error("unexpected request")
				}
				var req struct {
					Prompt string          `json:"prompt"`
					Stream bool            `json:"stream"`
					Format json.RawMessage `json:"format"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				if strings.Contains(req.Prompt, "SECRET_") || !strings.Contains(req.Prompt, "database connectivity problem") || req.Stream || len(req.Format) == 0 {
					t.Errorf("unexpected prompt or settings: %+v", req)
				}
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			results := []TestResult{aiFailureForTest()}
			before := append([]TestResult(nil), results...)
			got := analyzeFailures(aiConfigForTest(server.URL), results)
			if got.Status != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
			if !reflect.DeepEqual(before, results) {
				t.Fatal("AI altered readiness results")
			}
			if tc.want == "completed" && (len(got.SuggestedActions) == 0 || got.FailureIndexes[0] != 1) {
				t.Fatalf("missing diagnostics: %+v", got)
			}
		})
	}
}

func TestAIGuards(t *testing.T) {
	results := []TestResult{aiFailureForTest()}
	if got := analyzeFailures(AIConfig{}, results); got.Status != "disabled" {
		t.Fatal(got)
	}
	if got := analyzeFailures(aiConfigForTest("http://example.com"), []TestResult{{Passed: true}}); got.Status != "skipped_no_failures" {
		t.Fatal(got)
	}
	if got := analyzeFailures(aiConfigForTest("http://example.com"), results); got.Status != "unavailable" {
		t.Fatal(got)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(1200 * time.Millisecond) }))
	defer server.Close()
	if got := analyzeFailures(aiConfigForTest(server.URL), results); got.Status != "unavailable" {
		t.Fatal(got)
	}
}

func TestAIReportPersistence(t *testing.T) {
	report := Report{Total: 1, Failed: 1, Overall: "NOT READY", Results: []TestResult{aiFailureForTest()}, AIAnalysis: AIAnalysis{Status: "completed", Summary: "Investigate dependencies", PossibleCauses: []string{"Dependency failure"}, SuggestedActions: []string{"Inspect logs"}}}
	path, err := saveReport(t.TempDir(), report)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got Report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Overall != "NOT READY" || got.Failed != 1 || got.Results[0].Passed || got.AIAnalysis.Status != "completed" || len(got.AIAnalysis.SuggestedActions) != 1 {
		t.Fatalf("unexpected report: %+v", got)
	}
}
