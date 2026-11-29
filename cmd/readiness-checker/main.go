package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// JSON response received from backend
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

// Execute individual HTTP readiness check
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

	// Step 1: Send HTTP request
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

	// Step 2: Read response body
	const maxBodySize = 64 * 1024

	body, err := io.ReadAll(
		io.LimitReader(
			response.Body,
			maxBodySize+1,
		),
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
	if strings.TrimSpace(result.Service) == "" ||
		strings.TrimSpace(result.ActualState) == "" {

		result.ErrorType = "MISSING_JSON_FIELDS"
		result.Error = "Required service or status field missing"

		return result
	}

	// Step 7: Validate service state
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

// Display individual readiness result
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

	// Display failure details
	if !result.Passed {

		fmt.Printf(
			"  Error Type    : %s\n",
			result.ErrorType,
		)

		fmt.Printf(
			"  Error         : %s\n",
			result.Error,
		)

		// Structured input for future AI diagnostics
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

	// Allow custom YAML configuration path
	configPath := flag.String(
		"config",
		"config.yaml",
		"Path to YAML configuration file",
	)

	flag.Parse()

	fmt.Println("==========================================")
	fmt.Println(" AI Cloud Readiness Testing Framework")
	fmt.Println("==========================================")

	// Step 1: Load configuration
	config, err := loadConfig(*configPath)

	if err != nil {

		fmt.Fprintf(
			os.Stderr,
			"\nConfiguration error: %v\n",
			err,
		)

		os.Exit(2)
	}

	fmt.Printf(
		"\nConfiguration loaded : %s\n",
		*configPath,
	)

	fmt.Printf(
		"Configured endpoints : %d\n",
		len(config.Endpoints),
	)

	fmt.Printf(
		"HTTP timeout         : %d seconds\n",
		config.TimeoutSeconds,
	)

	// Step 2: Display future AI configuration
	if config.AI.Enabled {

		fmt.Println("AI diagnostics       : Requested")

		fmt.Printf(
			"AI provider          : %s\n",
			config.AI.Provider,
		)

		fmt.Printf(
			"AI model             : %s\n",
			config.AI.Model,
		)

		fmt.Println(
			"AI integration is not implemented yet.",
		)

	} else {

		fmt.Println(
			"AI diagnostics       : Disabled",
		)
	}

	// Step 3: Create HTTP client
	client := &http.Client{

		Timeout: time.Duration(
			config.TimeoutSeconds,
		) * time.Second,

		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {

			return http.ErrUseLastResponse
		},
	}

	passed := 0
	failed := 0

	suiteStart := time.Now()

	fmt.Println("\nExecuting readiness checks...")

	// Step 4: Execute configured tests
	for _, endpoint := range config.Endpoints {

		result := checkEndpoint(
			client,
			endpoint,
		)

		printResult(result)

		if result.Passed {
			passed++
		} else {
			failed++
		}
	}

	totalDuration := time.Since(suiteStart)

	// Step 5: Display summary
	fmt.Println("\n==========================================")
	fmt.Println(" TEST SUMMARY")
	fmt.Println("==========================================")

	fmt.Printf(
		"Total tests : %d\n",
		len(config.Endpoints),
	)

	fmt.Printf("Passed      : %d\n", passed)
	fmt.Printf("Failed      : %d\n", failed)

	fmt.Printf(
		"Duration    : %s\n",
		totalDuration.Round(time.Microsecond),
	)

	// Step 6: Return appropriate exit code
	if failed > 0 {

		fmt.Println("Overall     : NOT READY")

		os.Exit(1)
	}

	fmt.Println("Overall     : READY")
}
