package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// Structure of the JSON response
type ServiceResponse struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// Create reusable HTTP handlers
func serviceHandler(
	service string,
	status string,
	message string,
	statusCode int,
) http.HandlerFunc {

	return func(w http.ResponseWriter, r *http.Request) {

		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Content-Type", "application/json")

		response := ServiceResponse{
			Service: service,
			Status:  status,
			Message: message,
		}

		w.WriteHeader(statusCode)
		json.NewEncoder(w).Encode(response)
	}
}

func main() {

	mux := http.NewServeMux()

	// Health endpoint
	mux.HandleFunc("/healthz", serviceHandler(
		"cloud-backend",
		"healthy",
		"Application is running",
		http.StatusOK,
	))

	// Readiness endpoint
	mux.HandleFunc("/readyz", serviceHandler(
		"cloud-backend",
		"ready",
		"Application is ready to receive requests",
		http.StatusOK,
	))

	// Authentication service
	mux.HandleFunc("/api/auth/ready", serviceHandler(
		"authentication",
		"ready",
		"Authentication service is available",
		http.StatusOK,
	))

	// Payment service - simulated failure
	mux.HandleFunc("/api/payment/ready", serviceHandler(
		"payment",
		"not_ready",
		"Database connection unavailable",
		http.StatusServiceUnavailable,
	))

	// Data service
	mux.HandleFunc("/api/data/ready", serviceHandler(
		"data",
		"ready",
		"Data service is available",
		http.StatusOK,
	))

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("Cloud backend server started")
	log.Println("Listening on http://localhost:8080")

	log.Fatal(server.ListenAndServe())
}
