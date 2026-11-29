package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// Endpoint configuration
type Endpoint struct {
	Name           string
	URL            string
	ExpectedStatus int
	ExpectedState  string
}

// JSON response received from the backend
type ServiceResponse struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// Structured readiness test result
type TestResult struct {
	Name           string        `json:"name"`
	URL            string        `json:"url"`
	ExpectedStatus int           `json:"expected_http_status"`
	ActualStatus   int           `json:"actual_http_status"`
	ExpectedState  string        `json:"expected_state"`
	ActualState    string        `json:"actual_state"`
	Service        string        `json:"service"`
	Message        string        `json:"message"`
	ResponseTime   time.Duration `json:"-"`
	ResponseTimeMS float64       `json:"response_time_ms"`
	Passed         bool          `json:"passed"`
	ErrorType      string        `json:"error_type,omitempty"`
	Error          string        `json:"error,omitempty"`
}

// Execute an HTTP readiness check
func checkEndpoint(
	client *http.Client,
	endpoint Endpoint,
) (result TestResult) {

	result = TestResult{
		Name:           endpoint.Name,
		URL:            endpoint.URL,
		ExpectedStatus: endpoint.ExpectedStatus,
		ExpectedState:  endpoint.ExpectedState,
	}

	startTime := time.Now()

	// Measure complete check duration
	defer func() {
		result.ResponseTime = time.Since(startTime)
		result.ResponseTimeMS =
			float64(result.ResponseTime) /
				float64(time.Millisecond)
	}()

	// Step 1: Send HTTP GET request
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

	// Step 2: Read response body with a size limit
	const maxBodySize = 64 * 1024

	body, err := io.ReadAll(
		io.LimitReader(response.Body, maxBodySize+1),
	)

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

	// Step 3: Parse JSON response
	var serviceResponse ServiceResponse

	err = json.Unmarshal(body, &serviceResponse)

	if err != nil {
		result.ErrorType = "INVALID_JSON"
		result.Error = err.Error()
		return result
	}

	// Step 4: Extract service information
	result.Service = serviceResponse.Service
	result.ActualState = serviceResponse.Status
	result.Message = serviceResponse.Message

	// Step 5: Validate HTTP status
	if result.ActualStatus != result.ExpectedStatus {

		result.ErrorType = "HTTP_STATUS_MISMATCH"

		result.Error = fmt.Sprintf(
			"Expected HTTP %d but received HTTP %d",
			result.ExpectedStatus,
			result.ActualStatus,
		)

		return result
	}

	// Step 6: Validate required JSON fields
	if result.Service == "" || result.ActualState == "" {

		result.ErrorType = "MISSING_JSON_FIELDS"
		result.Error = "Required service or status field missing"

		return result
	}

	// Step 7: Validate application readiness state
	if result.ActualState != result.ExpectedState {

		result.ErrorType = "STATE_MISMATCH"

		result.Error = fmt.Sprintf(
			"Expected state '%s' but received '%s'",
			result.ExpectedState,
			result.ActualState,
		)

		return result
	}

	// Step 8: All validations passed
	result.Passed = true

	return result
}

// Display individual readiness test result
func printResult(result TestResult) {

	status := "PASS"

	if !result.Passed {
		status = "FAIL"
	}

	fmt.Printf(
		"\n[%s] %s\n",
		status,
		result.Name,
	)

	fmt.Printf(
		"  HTTP Status   : %d\n",
		result.ActualStatus,
	)

	fmt.Printf(
		"  Service State : %s\n",
		result.ActualState,
	)

	fmt.Printf(
		"  Response Time : %.2f ms\n",
		result.ResponseTimeMS,
	)

	if result.Message != "" {
		fmt.Printf(
			"  Message       : %s\n",
			result.Message,
		)
	}

	// Display failure information
	if !result.Passed {

		fmt.Printf(
			"  Error Type    : %s\n",
			result.ErrorType,
		)

		fmt.Printf(
			"  Error         : %s\n",
			result.Error,
		)

		// Generate structured diagnostic JSON
		// This will later be used by the AI module
		diagnosticJSON, err := json.MarshalIndent(
			result,
			"",
			"  ",
		)

		if err == nil {
			fmt.Println("\n  Diagnostic JSON:")
			fmt.Println(string(diagnosticJSON))
		}
	}
}

// Main application
func main() {

	fmt.Println("==========================================")
	fmt.Println(" AI Cloud Readiness Testing Framework")
	fmt.Println("==========================================")

	// HTTP client configuration
	client := &http.Client{
		Timeout: 5 * time.Second,

		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return http.ErrUseLastResponse
		},
	}

	// Endpoint configurations
	endpoints := []Endpoint{
		{
			Name:           "Application Health",
			URL:            "http://localhost:8080/healthz",
			ExpectedStatus: http.StatusOK,
			ExpectedState:  "healthy",
		},
		{
			Name:           "Application Readiness",
			URL:            "http://localhost:8080/readyz",
			ExpectedStatus: http.StatusOK,
			ExpectedState:  "ready",
		},
		{
			Name:           "Authentication Service",
			URL:            "http://localhost:8080/api/auth/ready",
			ExpectedStatus: http.StatusOK,
			ExpectedState:  "ready",
		},
		{
			Name:           "Payment Service",
			URL:            "http://localhost:8080/api/payment/ready",
			ExpectedStatus: http.StatusOK,
			ExpectedState:  "ready",
		},
		{
			Name:           "Data Service",
			URL:            "http://localhost:8080/api/data/ready",
			ExpectedStatus: http.StatusOK,
			ExpectedState:  "ready",
		},
	}

	passed := 0
	failed := 0

	suiteStart := time.Now()

	fmt.Println("\nExecuting readiness checks...")

	// Execute all configured readiness tests
	for _, endpoint := range endpoints {

		result := checkEndpoint(client, endpoint)

		printResult(result)

		if result.Passed {
			passed++
		} else {
			failed++
		}
	}

	totalDuration := time.Since(suiteStart)

	// Final test summary
	fmt.Println("\n==========================================")
	fmt.Println(" TEST SUMMARY")
	fmt.Println("==========================================")

	fmt.Printf("Total tests : %d\n", len(endpoints))
	fmt.Printf("Passed      : %d\n", passed)
	fmt.Printf("Failed      : %d\n", failed)
	fmt.Printf(
		"Duration    : %s\n",
		totalDuration.Round(time.Microsecond),
	)

	// Return failure exit code for CI/CD
	if failed > 0 {
		fmt.Println("Overall     : NOT READY")
		os.Exit(1)
	}

	fmt.Println("Overall     : READY")
}
