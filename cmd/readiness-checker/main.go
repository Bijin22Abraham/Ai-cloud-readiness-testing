package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

type ServiceResponse struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type TestResult struct {
	Name              string        `json:"name"`
	URL               string        `json:"url"`
	ExpectedStatus    int           `json:"expected_http_status"`
	ActualStatus      int           `json:"actual_http_status"`
	ExpectedState     string        `json:"expected_state"`
	ActualState       string        `json:"actual_state"`
	Service           string        `json:"service"`
	Message           string        `json:"message"`
	ResponseTime      time.Duration `json:"-"`
	ResponseTimeMS    float64       `json:"response_time_ms"`
	MaxResponseTimeMS int           `json:"max_response_time_ms"`
	Passed            bool          `json:"passed"`
	ErrorType         string        `json:"error_type,omitempty"`
	Error             string        `json:"error,omitempty"`
}

func checkEndpoint(client *http.Client, endpoint Endpoint) (result TestResult) {
	result = TestResult{Name: endpoint.Name, URL: endpoint.URL, ExpectedStatus: endpoint.ExpectedStatus, ExpectedState: endpoint.ExpectedState, MaxResponseTimeMS: endpoint.MaxResponseTimeMS}
	start := time.Now()
	defer func() {
		result.ResponseTime = time.Since(start)
		result.ResponseTimeMS = float64(result.ResponseTime) / float64(time.Millisecond)
		if result.Passed && endpoint.MaxResponseTimeMS > 0 && result.ResponseTime > time.Duration(endpoint.MaxResponseTimeMS)*time.Millisecond {
			result.Passed = false
			result.ErrorType = "LATENCY_THRESHOLD_EXCEEDED"
			result.Error = fmt.Sprintf("Response took %.2f ms; limit is %d ms", result.ResponseTimeMS, endpoint.MaxResponseTimeMS)
		}
	}()
	response, err := client.Get(endpoint.URL)
	if err != nil {
		result.ErrorType = "CONNECTION_ERROR"
		if os.IsTimeout(err) {
			result.ErrorType = "TIMEOUT"
		}
		result.Error = err.Error()
		return result
	}
	defer response.Body.Close()
	result.ActualStatus = response.StatusCode
	const maxBodySize = 64 * 1024
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize+1))
	if err != nil {
		result.ErrorType = "BODY_READ_ERROR"
		if os.IsTimeout(err) {
			result.ErrorType = "TIMEOUT"
		}
		result.Error = err.Error()
		return result
	}
	if len(body) > maxBodySize {
		result.ErrorType = "BODY_TOO_LARGE"
		result.Error = "Response exceeds 64 KiB limit"
		return result
	}
	var data ServiceResponse
	if err := json.Unmarshal(body, &data); err != nil {
		result.ErrorType = "INVALID_JSON"
		result.Error = err.Error()
		return result
	}
	result.Service, result.ActualState, result.Message = data.Service, data.Status, data.Message
	if result.ActualStatus != result.ExpectedStatus {
		result.ErrorType = "HTTP_STATUS_MISMATCH"
		result.Error = fmt.Sprintf("Expected HTTP %d but received HTTP %d", result.ExpectedStatus, result.ActualStatus)
		return result
	}
	if strings.TrimSpace(result.Service) == "" || strings.TrimSpace(result.ActualState) == "" {
		result.ErrorType = "MISSING_JSON_FIELDS"
		result.Error = "Required service or status field missing"
		return result
	}
	if result.ActualState != result.ExpectedState {
		result.ErrorType = "STATE_MISMATCH"
		result.Error = fmt.Sprintf("Expected state '%s' but received '%s'", result.ExpectedState, result.ActualState)
		return result
	}
	result.Passed = true
	return result
}

func printResult(result TestResult) {
	status := "PASS"
	if !result.Passed {
		status = "FAIL"
	}
	fmt.Printf("\n[%s] %s\n", status, result.Name)
	fmt.Printf("  HTTP Status   : %d\n", result.ActualStatus)
	fmt.Printf("  Service State : %s\n", result.ActualState)
	fmt.Printf("  Response Time : %.2f ms\n", result.ResponseTimeMS)
	if result.Message != "" {
		fmt.Printf("  Message       : %s\n", result.Message)
	}
	if !result.Passed {
		fmt.Printf("  Error Type    : %s\n  Error         : %s\n", result.ErrorType, result.Error)
		if data, err := json.MarshalIndent(result, "", "  "); err == nil {
			fmt.Printf("\n  Diagnostic JSON:\n%s\n", data)
		}
	}
}

func main() {
	configPath := flag.String("config", "config.yaml", "Path to YAML configuration file")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	fmt.Println("AI Cloud Readiness Testing Framework")
	config, err := loadConfig(*configPath)
	if err != nil {
		logger.Error("configuration_error", "error", err.Error())
		os.Exit(2)
	}
	fmt.Printf("Configuration loaded : %s\nConfigured endpoints : %d\nHTTP timeout         : %d seconds\n", *configPath, len(config.Endpoints), config.TimeoutSeconds)
	if config.AI.Enabled {
		fmt.Printf("AI diagnostics       : Enabled (%s / %s)\n", config.AI.Provider, config.AI.Model)
	} else {
		fmt.Println("AI diagnostics       : Disabled")
	}
	client := &http.Client{Timeout: time.Duration(config.TimeoutSeconds) * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	report := Report{StartedAt: time.Now().UTC(), Total: len(config.Endpoints), AIRequested: config.AI.Enabled, Results: make([]TestResult, 0, len(config.Endpoints))}
	logger.Info("suite_started", "endpoints", report.Total)
	for _, endpoint := range config.Endpoints {
		result := checkEndpoint(client, endpoint)
		report.Results = append(report.Results, result)
		printResult(result)
		if result.Passed {
			report.Passed++
			logger.Info("endpoint_passed", "name", result.Name, "http_status", result.ActualStatus, "response_time_ms", result.ResponseTimeMS)
		} else {
			report.Failed++
			logger.Warn("endpoint_failed", "name", result.Name, "http_status", result.ActualStatus, "response_time_ms", result.ResponseTimeMS, "error_type", result.ErrorType)
		}
	}
	report.FinishedAt = time.Now().UTC()
	report.DurationMS = float64(report.FinishedAt.Sub(report.StartedAt)) / float64(time.Millisecond)
	report.Overall = "READY"
	if report.Failed > 0 {
		report.Overall = "NOT READY"
	}
	fmt.Printf("\nTEST SUMMARY\nTotal tests : %d\nPassed      : %d\nFailed      : %d\nDuration    : %.2f ms\nOverall     : %s\n", report.Total, report.Passed, report.Failed, report.DurationMS, report.Overall)
	report.AIAnalysis = analyzeFailures(config.AI, report.Results)
	fmt.Printf("AI analysis : %s\n", report.AIAnalysis.Status)
	if report.AIAnalysis.Status == "completed" {
		fmt.Printf("AI summary (advisory): %q\n", report.AIAnalysis.Summary)
		for _, cause := range report.AIAnalysis.PossibleCauses {
			fmt.Printf("  Possible cause: %q\n", cause)
		}
		for _, action := range report.AIAnalysis.SuggestedActions {
			fmt.Printf("  Suggested action: %q\n", action)
		}
		logger.Info("ai_completed", "duration_ms", report.AIAnalysis.DurationMS)
	} else if report.AIAnalysis.Status == "unavailable" {
		fmt.Printf("AI unavailable: %s\n", report.AIAnalysis.Error)
		logger.Warn("ai_unavailable", "error", report.AIAnalysis.Error)
	}
	path, err := saveReport(config.ReportDirectory, report)
	if err != nil {
		logger.Error("report_write_failed", "error", err.Error())
		os.Exit(2)
	}
	fmt.Printf("Report saved: %s\n", path)
	logger.Info("suite_finished", "passed", report.Passed, "failed", report.Failed, "overall", report.Overall, "report", path)
	if report.Failed > 0 {
		os.Exit(1)
	}
}
