package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"
)

type ServiceResponse struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

func serviceHandler(service, status, message string, statusCode int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		if err := json.NewEncoder(w).Encode(ServiceResponse{Service: service, Status: status, Message: message}); err != nil {
			log.Printf("response encoding failed: %v", err)
		}
	}
}

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address (use 127.0.0.1:0 for a free port)")
	paymentReady := flag.Bool("payment-ready", false, "Simulate a ready payment service")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", serviceHandler("cloud-backend", "healthy", "Application is running", http.StatusOK))
	mux.HandleFunc("/readyz", serviceHandler("cloud-backend", "ready", "Application is ready to receive requests", http.StatusOK))
	mux.HandleFunc("/api/auth/ready", serviceHandler("authentication", "ready", "Authentication service is available", http.StatusOK))
	if *paymentReady {
		mux.HandleFunc("/api/payment/ready", serviceHandler("payment", "ready", "Payment service is available", http.StatusOK))
	} else {
		mux.HandleFunc("/api/payment/ready", serviceHandler("payment", "not_ready", "Database connection unavailable", http.StatusServiceUnavailable))
	}
	mux.HandleFunc("/api/data/ready", serviceHandler("data", "ready", "Data service is available", http.StatusOK))
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	fmt.Printf("Listening on http://%s\n", listener.Addr())
	log.Println("Cloud backend server started")
	log.Fatal(server.Serve(listener))
}
