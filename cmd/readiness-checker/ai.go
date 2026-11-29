package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AIAnalysis is advisory metadata, separate from the readiness verdict.
type AIAnalysis struct {
	Status           string   `json:"status"`
	Model            string   `json:"model,omitempty"`
	DurationMS       float64  `json:"duration_ms,omitempty"`
	FailureIndexes   []int    `json:"failure_indexes,omitempty"`
	Summary          string   `json:"summary,omitempty"`
	PossibleCauses   []string `json:"possible_causes,omitempty"`
	SuggestedActions []string `json:"suggested_actions,omitempty"`
	Error            string   `json:"error,omitempty"`
}

// Only allowlisted fields leave the readiness engine. No URLs, raw messages,
// service names, error strings, headers or credentials are sent to the model.
type diagnosticInput struct {
	CheckIndex    int     `json:"check_index"`
	ExpectedHTTP  int     `json:"expected_http_status"`
	ActualHTTP    int     `json:"actual_http_status"`
	ExpectedState string  `json:"expected_state"`
	ActualState   string  `json:"actual_state"`
	ErrorType     string  `json:"error_type"`
	ResponseMS    float64 `json:"response_time_ms"`
	LimitMS       int     `json:"max_response_time_ms"`
	Hint          string  `json:"hint,omitempty"`
}

func safeState(s string) string {
	switch s {
	case "ready", "not_ready", "healthy", "unhealthy", "":
		return s
	default:
		return "other"
	}
}
func safeErrorType(s string) string {
	switch s {
	case "CONNECTION_ERROR", "TIMEOUT", "BODY_READ_ERROR", "BODY_TOO_LARGE", "INVALID_JSON", "MISSING_JSON_FIELDS", "HTTP_STATUS_MISMATCH", "STATE_MISMATCH", "LATENCY_THRESHOLD_EXCEEDED":
		return s
	default:
		return "OTHER"
	}
}
func failureInputs(results []TestResult) []diagnosticInput {
	var failures []diagnosticInput
	for i, r := range results {
		if r.Passed {
			continue
		}
		d := diagnosticInput{CheckIndex: i + 1, ExpectedHTTP: r.ExpectedStatus, ActualHTTP: r.ActualStatus, ExpectedState: safeState(r.ExpectedState), ActualState: safeState(r.ActualState), ErrorType: safeErrorType(r.ErrorType), ResponseMS: r.ResponseTimeMS, LimitMS: r.MaxResponseTimeMS}
		// Recognize a known mock message without forwarding arbitrary backend text.
		if r.Message == "Database connection unavailable" {
			d.Hint = "Backend reports a database connectivity problem"
		}
		failures = append(failures, d)
		if len(failures) == 10 {
			break
		} // Bound prompt size; only first ten failures.
	}
	return failures
}

func localGenerateURL(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("AI base_url must be a local HTTP origin")
	}
	host := u.Hostname()
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("AI base_url must use a loopback address")
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	u.Host = net.JoinHostPort(host, port)
	u.Path = "/api/generate"
	u.RawPath = ""
	return u.String(), nil
}

const outputSchema = `{"type":"object","properties":{"summary":{"type":"string"},"possible_causes":{"type":"array","items":{"type":"string"}},"suggested_actions":{"type":"array","items":{"type":"string"}}},"required":["summary","possible_causes","suggested_actions"],"additionalProperties":false}`

type modelOutput struct {
	Summary          string   `json:"summary"`
	PossibleCauses   []string `json:"possible_causes"`
	SuggestedActions []string `json:"suggested_actions"`
}

// Run at most one bounded AI request per suite. Failure does not alter verdicts.
func analyzeFailures(config AIConfig, results []TestResult) (analysis AIAnalysis) {
	if !config.Enabled {
		return AIAnalysis{Status: "disabled"}
	}
	analysis = AIAnalysis{Status: "skipped_no_failures", Model: config.Model}
	failures := failureInputs(results)
	if len(failures) == 0 {
		return analysis
	}
	for _, f := range failures {
		analysis.FailureIndexes = append(analysis.FailureIndexes, f.CheckIndex)
	}
	analysis.Status = "unavailable"
	start := time.Now()
	defer func() { analysis.DurationMS = float64(time.Since(start)) / float64(time.Millisecond) }()
	if config.Provider != "ollama" || config.TimeoutSeconds < 1 || config.TimeoutSeconds > 300 {
		analysis.Error = "Invalid AI settings"
		return analysis
	}
	endpoint, err := localGenerateURL(config.BaseURL)
	if err != nil {
		analysis.Error = err.Error()
		return analysis
	}
	evidence, err := json.Marshal(failures)
	if err != nil {
		analysis.Error = "Cannot encode diagnostic evidence"
		return analysis
	}
	payload := struct {
		Model   string          `json:"model"`
		System  string          `json:"system"`
		Prompt  string          `json:"prompt"`
		Stream  bool            `json:"stream"`
		Format  json.RawMessage `json:"format"`
		Options map[string]any  `json:"options"`
	}{config.Model, "You are a cloud troubleshooting assistant. Only suggest possible causes and safe diagnostic checks. Do not claim a root cause is verified. Do not propose destructive commands or change readiness verdicts. Return JSON matching the schema.", "Analyze the following failure evidence. Refer to check_index (1-based position in results) as needed. Keep the summary short, and provide 1-3 possible causes and 1-4 suggested actions. Evidence: " + string(evidence), false, json.RawMessage(outputSchema), map[string]any{"temperature": 0, "num_predict": 512}}
	data, err := json.Marshal(payload)
	if err != nil {
		analysis.Error = "Cannot encode AI request"
		return analysis
	}
	transport := &http.Transport{} // No environment proxy; local only.
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Duration(config.TimeoutSeconds) * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Post(endpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		analysis.Error = "Ollama request failed (connection or timeout)"
		return analysis
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		analysis.Error = fmt.Sprintf("Ollama returned HTTP %d", resp.StatusCode)
		return analysis
	}
	const max = 256 * 1024
	raw, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil || len(raw) > max {
		analysis.Error = "Cannot read bounded AI response"
		return analysis
	}
	var envelope struct {
		Response   string `json:"response"`
		Done       bool   `json:"done"`
		DoneReason string `json:"done_reason"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.Done || envelope.DoneReason == "length" {
		analysis.Error = "Invalid or incomplete Ollama response"
		return analysis
	}
	var output modelOutput
	if json.Unmarshal([]byte(envelope.Response), &output) != nil || !validModelOutput(output) {
		analysis.Error = "Invalid structured AI output"
		return analysis
	}
	analysis.Status = "completed"
	analysis.Summary = output.Summary
	analysis.PossibleCauses = output.PossibleCauses
	analysis.SuggestedActions = output.SuggestedActions
	return analysis
}

func validModelOutput(out modelOutput) bool {
	if strings.TrimSpace(out.Summary) == "" || len(out.Summary) > 2000 || len(out.PossibleCauses) < 1 || len(out.PossibleCauses) > 8 || len(out.SuggestedActions) < 1 || len(out.SuggestedActions) > 8 {
		return false
	}
	for _, items := range [][]string{out.PossibleCauses, out.SuggestedActions} {
		for _, s := range items {
			if strings.TrimSpace(s) == "" || len(s) > 1000 {
				return false
			}
		}
	}
	return true
}
