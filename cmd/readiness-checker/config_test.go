package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validConfigForTest() Config {
	return Config{TimeoutSeconds: 5, ReportDirectory: "reports", Endpoints: []Endpoint{{Name: "test", URL: "http://localhost:8080/readyz", ExpectedStatus: 200, ExpectedState: "ready", MaxResponseTimeMS: 1000}}, AI: AIConfig{Enabled: true, Provider: "ollama", Model: "llama3.2", BaseURL: "http://localhost:11434", TimeoutSeconds: 60}}
}

func TestValidateConfig(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Config)
		want string
	}{
		{"valid", func(c *Config) {}, ""},
		{"timeout", func(c *Config) { c.TimeoutSeconds = 0 }, "timeout_seconds"},
		{"report directory", func(c *Config) { c.ReportDirectory = " " }, "report_directory"},
		{"no endpoints", func(c *Config) { c.Endpoints = nil }, "at least one endpoint"},
		{"blank name", func(c *Config) { c.Endpoints[0].Name = " " }, "name is required"},
		{"duplicate name", func(c *Config) { c.Endpoints = append(c.Endpoints, c.Endpoints[0]) }, "duplicate endpoint"},
		{"bad URL", func(c *Config) { c.Endpoints[0].URL = "ftp://localhost" }, "invalid HTTP"},
		{"URL credentials", func(c *Config) { c.Endpoints[0].URL = "http://user:pass@localhost" }, "invalid HTTP"},
		{"bad status", func(c *Config) { c.Endpoints[0].ExpectedStatus = 999 }, "invalid expected HTTP status"},
		{"empty state", func(c *Config) { c.Endpoints[0].ExpectedState = " " }, "expected_state"},
		{"negative threshold", func(c *Config) { c.Endpoints[0].MaxResponseTimeMS = -1 }, "max_response_time_ms"},
		{"threshold above timeout", func(c *Config) { c.Endpoints[0].MaxResponseTimeMS = 5001 }, "max_response_time_ms"},
		{"threshold disabled", func(c *Config) { c.Endpoints[0].MaxResponseTimeMS = 0 }, ""},
		{"AI provider", func(c *Config) { c.AI.Provider = "unknown" }, "unsupported AI provider"},
		{"AI model", func(c *Config) { c.AI.Model = "" }, "AI model"},
		{"AI URL", func(c *Config) { c.AI.BaseURL = "invalid" }, "invalid AI base_url"},
		{"AI timeout", func(c *Config) { c.AI.TimeoutSeconds = 0 }, "AI timeout"},
		{"AI disabled", func(c *Config) { c.AI = AIConfig{} }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validConfigForTest()
			tc.edit(&c)
			err := validateConfig(c)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v; want %q", err, tc.want)
			}
		})
	}
}

const validYAML = `timeout_seconds: 5
report_directory: reports
endpoints:
  - name: test
    url: http://localhost:8080/readyz
    expected_status: 200
    expected_state: ready
    max_response_time_ms: 1000
ai:
  enabled: false
`

func TestLoadConfig(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"valid", validYAML, ""},
		{"unknown key", strings.Replace(validYAML, "timeout_seconds:", "timeout_second:", 1), "invalid YAML"},
		{"malformed", "endpoints: [", "invalid YAML"},
		{"multiple documents", validYAML + "---\n{}\n", "exactly one YAML document"},
		{"invalid values", strings.Replace(validYAML, "timeout_seconds: 5", "timeout_seconds: -1", 1), "timeout_seconds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(p, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			c, err := loadConfig(p)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("error=%v; want %q", err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.TimeoutSeconds != 5 || len(c.Endpoints) != 1 || c.Endpoints[0].ExpectedState != "ready" {
				t.Fatalf("unexpected config: %+v", c)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		_, err := loadConfig(filepath.Join(t.TempDir(), "missing.yaml"))
		if err == nil || !strings.Contains(err.Error(), "cannot open") {
			t.Fatalf("error=%v", err)
		}
	})
}
