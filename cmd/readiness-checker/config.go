package main

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Endpoint struct {
	Name              string `yaml:"name"`
	URL               string `yaml:"url"`
	ExpectedStatus    int    `yaml:"expected_status"`
	ExpectedState     string `yaml:"expected_state"`
	MaxResponseTimeMS int    `yaml:"max_response_time_ms"`
}

type AIConfig struct {
	Enabled        bool   `yaml:"enabled"`
	Provider       string `yaml:"provider"`
	Model          string `yaml:"model"`
	BaseURL        string `yaml:"base_url"`
	TimeoutSeconds int    `yaml:"timeout_seconds"`
}

type Config struct {
	TimeoutSeconds  int        `yaml:"timeout_seconds"`
	ReportDirectory string     `yaml:"report_directory"`
	Endpoints       []Endpoint `yaml:"endpoints"`
	AI              AIConfig   `yaml:"ai"`
}

func loadConfig(path string) (Config, error) {
	var config Config
	file, err := os.Open(path)
	if err != nil {
		return config, fmt.Errorf("cannot open configuration file: %w", err)
	}
	defer file.Close()
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		return config, fmt.Errorf("invalid YAML configuration: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return config, fmt.Errorf("configuration must contain exactly one YAML document")
	}
	if err := validateConfig(config); err != nil {
		return config, err
	}
	return config, nil
}

func validHTTPURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}

func validateConfig(config Config) error {
	if config.TimeoutSeconds < 1 || config.TimeoutSeconds > 300 {
		return fmt.Errorf("timeout_seconds must be between 1 and 300")
	}
	if strings.TrimSpace(config.ReportDirectory) == "" {
		return fmt.Errorf("report_directory is required")
	}
	if len(config.Endpoints) == 0 {
		return fmt.Errorf("at least one endpoint must be configured")
	}
	seen := make(map[string]bool)
	for i, endpoint := range config.Endpoints {
		name := strings.TrimSpace(endpoint.Name)
		if name == "" {
			return fmt.Errorf("endpoint %d: name is required", i+1)
		}
		if seen[name] {
			return fmt.Errorf("duplicate endpoint name: %s", name)
		}
		seen[name] = true
		if !validHTTPURL(endpoint.URL) {
			return fmt.Errorf("%s: invalid HTTP or HTTPS URL", name)
		}
		if endpoint.ExpectedStatus < 200 || endpoint.ExpectedStatus > 599 {
			return fmt.Errorf("%s: invalid expected HTTP status", name)
		}
		if strings.TrimSpace(endpoint.ExpectedState) == "" {
			return fmt.Errorf("%s: expected_state is required", name)
		}
		if endpoint.MaxResponseTimeMS < 0 || endpoint.MaxResponseTimeMS > config.TimeoutSeconds*1000 {
			return fmt.Errorf("%s: max_response_time_ms must be between 0 and %d", name, config.TimeoutSeconds*1000)
		}
	}
	if config.AI.Enabled {
		if config.AI.Provider != "ollama" {
			return fmt.Errorf("unsupported AI provider")
		}
		if strings.TrimSpace(config.AI.Model) == "" {
			return fmt.Errorf("AI model is required")
		}
		if !validHTTPURL(config.AI.BaseURL) {
			return fmt.Errorf("invalid AI base_url")
		}
		if config.AI.TimeoutSeconds < 1 || config.AI.TimeoutSeconds > 300 {
			return fmt.Errorf("AI timeout must be between 1 and 300 seconds")
		}
	}
	return nil
}
