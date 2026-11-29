package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveReport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports")
	now := time.Now().UTC()
	report := Report{StartedAt: now, FinishedAt: now, Total: 1, Failed: 1, Overall: "NOT READY", Results: []TestResult{{Name: "payment", ActualStatus: 503, ActualState: "not_ready", ErrorType: "HTTP_STATUS_MISMATCH", Message: "Database connection unavailable"}}}
	a, err := saveReport(dir, report)
	if err != nil {
		t.Fatal(err)
	}
	b, err := saveReport(dir, report)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || !strings.HasSuffix(a, ".json") {
		t.Fatalf("bad filenames: %q %q", a, b)
	}
	data, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	var got Report
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.Failed != 1 || len(got.Results) != 1 || got.Results[0].Message != report.Results[0].Message || got.Results[0].ErrorType != "HTTP_STATUS_MISMATCH" {
		t.Fatalf("unexpected report: %+v", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected two reports, got %d", len(entries))
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatal("temporary report remains")
		}
	}
}

func TestSaveReportErrors(t *testing.T) {
	t.Run("directory is a file", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := saveReport(p, Report{}); err == nil {
			t.Fatal("expected report write failure")
		}
	})
	t.Run("invalid JSON number", func(t *testing.T) {
		dir := t.TempDir()
		if _, err := saveReport(dir, Report{DurationMS: math.NaN()}); err == nil {
			t.Fatal("expected JSON encoding failure")
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatal("partial report remained")
		}
	})
}
