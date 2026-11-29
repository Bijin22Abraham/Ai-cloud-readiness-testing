package main

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Configuration for an individual endpoint
type Endpoint struct {
	Name           string `yaml:"name"`
	URL            string `yaml:"url"`
	ExpectedStatus int    `yaml:"expected_status"`
	ExpectedState  string `yaml:"expected_state"`
}

// Future AI configuration
type AIConfig struct {
	Enabled        bool   `yaml:"enabled"`
	Provider       string `yaml:"provider"`
	Model          string `yaml:"model"`
	BaseURL        string `yaml:"base_url"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

// Complete application configuration
type Config struct {
	TimeoutSeconds int        `yaml:"timeout_seconds"`
	Endpoints      []Endpoint `yaml:"endpoints"`
	AI             AIConfig   `yaml:"ai"`
}

// Load YAML configuration from a file
func loadConfig(path string) (Config, error) {

	var config Config

	file, err := os.Open(path)

	if err != nil {
		return config, fmt.Errorf(
			"cannot open configuration file: %w", err,
		)
	}

	defer file.Close()

	// Strict YAML decoding
	decoder := yaml.NewDecoder(file)

	// Reject unknown configuration fields
	decoder.KnownFields(true)

	if err := decoder.Decode(&config); err != nil {
		return config, fmt.Errorf(
			"invalid YAML configuration: %w", err,
		)
	}

	// Only one YAML document is supported
	var extra interface{}

	if err := decoder.Decode(&extra); err != io.EOF {
		return config, fmt.Errorf(
			"configuration must contain exactly one YAML document",
		)
	}

	// Validate configuration values
	if err := validateConfig(config); err != nil {
		return config, err
	}

	return config, nil
}

// Validate HTTP or HTTPS URLs
func validHTTPURL(address string) bool {

	parsedURL, err := url.Parse(address)

	if err != nil {
		return false
	}

	return (parsedURL.Scheme == "http" ||
		parsedURL.Scheme == "https") &&
		parsedURL.Hostname() != "" &&
		parsedURL.User == nil &&
		parsedURL.Fragment == ""
}

// Validate configuration settings
func validateConfig(config Config) error {

	// Validate HTTP timeout
	if config.TimeoutSeconds < 1 ||
		config.TimeoutSeconds > 300 {

		return fmt.Errorf(
			"timeout_seconds must be between 1 and 300",
		)
	}

	// At least one endpoint is required
	if len(config.Endpoints) == 0 {
		return fmt.Errorf(
			"at least one endpoint must be configured",
		)
	}

	// Prevent duplicate endpoint names
	seenNames := make(map[string]bool)

	for index, endpoint := range config.Endpoints {

		name := strings.TrimSpace(endpoint.Name)

		if name == "" {
			return fmt.Errorf(
				"endpoint %d: name is required",
				index+1,
			)
		}

		if seenNames[name] {
			return fmt.Errorf(
				"duplicate endpoint name: %s", name,
			)
		}

		seenNames[name] = true

		// Validate endpoint URL
		if !validHTTPURL(endpoint.URL) {
			return fmt.Errorf(
				"%s: invalid HTTP or HTTPS URL",
				name,
			)
		}

		// Validate expected HTTP status
		if endpoint.ExpectedStatus < 200 ||
			endpoint.ExpectedStatus > 599 {

			return fmt.Errorf(
				"%s: invalid expected HTTP status",
				name,
			)
		}

		// Validate expected JSON state
		if strings.TrimSpace(endpoint.ExpectedState) == "" {
			return fmt.Errorf(
				"%s: expected_state is required",
				name,
			)
		}
	}

	// Validate future AI configuration
	if config.AI.Enabled {

		if config.AI.Provider != "ollama" {
			return fmt.Errorf(
				"unsupported AI provider",
			)
		}

		if strings.TrimSpace(config.AI.Model) == "" {
			return fmt.Errorf(
				"AI model is required",
			)
		}

		if !validHTTPURL(config.AI.BaseURL) {
			return fmt.Errorf(
				"invalid AI base_url",
			)
		}

		if config.AI.TimeoutSeconds < 1 ||
			config.AI.TimeoutSeconds > 300 {

			return fmt.Errorf(
				"AI timeout must be between 1 and 300 seconds",
			)
		}
	}

	return nil
}
