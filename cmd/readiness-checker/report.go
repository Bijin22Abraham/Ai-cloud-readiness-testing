package main

import (
	"encoding/json"
	"os"
	"strings"
	"time"
)

type Report struct {
	StartedAt   time.Time    `json:"started_at"`
	FinishedAt  time.Time    `json:"finished_at"`
	DurationMS  float64      `json:"duration_ms"`
	Total       int          `json:"total"`
	Passed      int          `json:"passed"`
	Failed      int          `json:"failed"`
	Overall     string       `json:"overall"`
	AIRequested bool         `json:"ai_requested"`
	Results     []TestResult `json:"results"`
	AIAnalysis  AIAnalysis   `json:"ai_analysis"`
}

func saveReport(directory string, report Report) (string, error) {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	stamp := report.StartedAt.UTC().Format("20060102T150405Z")
	file, err := os.CreateTemp(directory, "readiness-"+stamp+"-*.json.tmp")
	if err != nil {
		return "", err
	}
	tempPath := file.Name()
	defer os.Remove(tempPath)
	defer file.Close()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	finalPath := strings.TrimSuffix(tempPath, ".tmp")
	if err := os.Rename(tempPath, finalPath); err != nil {
		return "", err
	}
	return finalPath, nil
}
