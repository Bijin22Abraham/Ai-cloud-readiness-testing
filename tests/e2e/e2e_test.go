//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func build(t *testing.T, root, output, pkg string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", output, pkg)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
}

func startBackend(t *testing.T, binary string, ready bool) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, binary, "-addr", "127.0.0.1:0", fmt.Sprintf("-payment-ready=%t", ready))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	lines := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		if scanner.Scan() {
			lines <- scanner.Text()
		} else {
			lines <- ""
		}
		for scanner.Scan() {
		}
	}()
	select {
	case line := <-lines:
		if !strings.HasPrefix(line, "Listening on http://") {
			t.Fatalf("backend failed to start: %q", line)
		}
		return strings.TrimPrefix(line, "Listening on ")
	case <-time.After(5 * time.Second):
		t.Fatal("backend startup timed out")
	}
	return ""
}

func runChecker(t *testing.T, binary, config string, want int) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binary, "-config", config).CombinedOutput()
	code := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("checker failed to launch: %v", err)
		}
		code = exit.ExitCode()
	}
	if code != want {
		t.Fatalf("exit code %d, want %d\n%s", code, want, out)
	}
	return string(out)
}

func TestEndToEnd(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	backend := filepath.Join(dir, "mock-service")
	checker := filepath.Join(dir, "readiness-checker")
	build(t, root, backend, "./cmd/mock-service")
	build(t, root, checker, "./cmd/readiness-checker")
	original, err := os.ReadFile(filepath.Join(root, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name                 string
		ready                bool
		exit, passed, failed int
		overall              string
	}{{"partial failure", false, 1, 4, 1, "NOT READY"}, {"all ready", true, 0, 5, 0, "READY"}} {
		t.Run(scenario.name, func(t *testing.T) {
			base := startBackend(t, backend, scenario.ready)
			work := t.TempDir()
			reports := filepath.Join(work, "reports")
			config := filepath.Join(work, "config.yaml")
			text := strings.ReplaceAll(string(original), "http://localhost:8080", base)
			text = strings.Replace(text, "report_directory: reports", "report_directory: "+fmt.Sprintf("%q", reports), 1)
			if err := os.WriteFile(config, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
			out := runChecker(t, checker, config, scenario.exit)
			if !strings.Contains(out, "Report saved:") {
				t.Fatalf("missing report message: %s", out)
			}
			files, err := filepath.Glob(filepath.Join(reports, "*.json"))
			if err != nil || len(files) != 1 {
				t.Fatalf("report files=%v, error=%v", files, err)
			}
			data, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				Total   int    `json:"total"`
				Passed  int    `json:"passed"`
				Failed  int    `json:"failed"`
				Overall string `json:"overall"`
				Results []struct {
					Name         string `json:"name"`
					Passed       bool   `json:"passed"`
					ActualStatus int    `json:"actual_http_status"`
					ErrorType    string `json:"error_type"`
					Message      string `json:"message"`
				} `json:"results"`
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if report.Total != 5 || report.Passed != scenario.passed || report.Failed != scenario.failed || report.Overall != scenario.overall || len(report.Results) != 5 {
				t.Fatalf("unexpected report: %+v", report)
			}
			found := false
			for _, r := range report.Results {
				if r.Name == "Payment Service" {
					found = true
					if r.Passed != scenario.ready {
						t.Fatalf("unexpected payment result: %+v", r)
					}
					if !scenario.ready && (r.ActualStatus != 503 || r.ErrorType != "HTTP_STATUS_MISMATCH" || r.Message != "Database connection unavailable") {
						t.Fatalf("missing failure evidence: %+v", r)
					}
				}
			}
			if !found {
				t.Fatal("payment result missing")
			}
		})
	}
	t.Run("missing configuration", func(t *testing.T) {
		out := runChecker(t, checker, filepath.Join(t.TempDir(), "missing.yaml"), 2)
		if !strings.Contains(out, "configuration_error") {
			t.Fatalf("missing configuration log: %s", out)
		}
	})
}
