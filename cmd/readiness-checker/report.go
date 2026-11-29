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
}

func saveReport(
	directory string,
	report Report,
) (string, error) {

	// Create report directory automatically
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}

	// Generate UTC timestamp
	stamp := report.StartedAt.UTC().
		Format("20060102T150405Z")

	// Create a uniquely named temporary report
	file, err := os.CreateTemp(
		directory,
		"readiness-"+stamp+"-*.json.tmp",
	)

	if err != nil {
		return "", err
	}

	tempPath := file.Name()

	defer os.Remove(tempPath)
	defer file.Close()

	// Convert report structure into JSON
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(report); err != nil {
		return "", err
	}

	if err := file.Close(); err != nil {
		return "", err
	}

	// Publish the completed report
	finalPath := strings.TrimSuffix(
		tempPath,
		".tmp",
	)

	if err := os.Rename(tempPath, finalPath); err != nil {
		return "", err
	}

	return finalPath, nil
}
