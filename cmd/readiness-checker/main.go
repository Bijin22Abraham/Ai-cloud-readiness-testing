package main

import (
	"fmt"
	"net/http"
	"os"
	"time"
)

// Endpoint configuration
type Endpoint struct {
	Name           string
	URL            string
	ExpectedStatus int
}

// Result of an individual readiness test
type TestResult struct {
	Name           string
	URL            string
	ExpectedStatus int
	ActualStatus   int
	ResponseTime   time.Duration
	Passed         bool
	Error          string
}

// Execute an HTTP readiness check
func checkEndpoint(client *http.Client, endpoint Endpoint) TestResult {

	result := TestResult{
		Name:           endpoint.Name,
		URL:            endpoint.URL,
		ExpectedStatus: endpoint.ExpectedStatus,
	}

	startTime := time.Now()

	// Send HTTP GET request
	response, err := client.Get(endpoint.URL)

	// Measure time until response headers
	result.ResponseTime = time.Since(startTime)

	// Handle connection errors and timeouts
	if err != nil {
		result.Passed = false
		result.Error = err.Error()
		return result
	}

	defer response.Body.Close()

	// Store actual HTTP status
	result.ActualStatus = response.StatusCode

	// Compare actual and expected status
	result.Passed = result.ActualStatus == result.ExpectedStatus

	if !result.Passed {
		result.Error = fmt.Sprintf(
			"Expected HTTP %d but received HTTP %d",
			result.ExpectedStatus,
			result.ActualStatus,
		)
	}

	return result
}

// Display individual test result
func printResult(result TestResult) {

	status := "PASS"

	if !result.Passed {
		status = "FAIL"
	}

	fmt.Printf(
		"[%s] %s | HTTP %d | %s\n",
		status,
		result.Name,
		result.ActualStatus,
		result.ResponseTime.Round(time.Microsecond),
	)

	if result.Error != "" {
		fmt.Printf("       Error: %s\n", result.Error)
	}
}

func main() {

	fmt.Println("==========================================")
	fmt.Println(" AI Cloud Readiness Testing Framework")
	fmt.Println("==========================================")

	// HTTP client with request timeout
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// List of services to test
	endpoints := []Endpoint{
		{
			Name:           "Application Health",
			URL:            "http://localhost:8080/healthz",
			ExpectedStatus: http.StatusOK,
		},
		{
			Name:           "Application Readiness",
			URL:            "http://localhost:8080/readyz",
			ExpectedStatus: http.StatusOK,
		},
		{
			Name:           "Authentication Service",
			URL:            "http://localhost:8080/api/auth/ready",
			ExpectedStatus: http.StatusOK,
		},
		{
			Name:           "Payment Service",
			URL:            "http://localhost:8080/api/payment/ready",
			ExpectedStatus: http.StatusOK,
		},
		{
			Name:           "Data Service",
			URL:            "http://localhost:8080/api/data/ready",
			ExpectedStatus: http.StatusOK,
		},
	}

	passed := 0
	failed := 0

	suiteStart := time.Now()

	fmt.Println("\nExecuting readiness checks...")

	// Test every configured endpoint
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
	fmt.Printf("Duration    : %s\n", totalDuration.Round(time.Microsecond))

	if failed > 0 {
		fmt.Println("Overall     : NOT READY")
		os.Exit(1)
	}

	fmt.Println("Overall     : READY")
}
