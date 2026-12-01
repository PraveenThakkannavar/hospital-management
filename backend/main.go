package main

import (
	"log"
	"net/http"
	"os"

	"hospital-management/cache"
	"hospital-management/database"
	"hospital-management/handlers"
)

func main() {
	database.InitPostgres()
	cache.InitRedis()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handlers.HealthCheck)
	mux.HandleFunc("POST /api/patients", handlers.CreatePatient)
	mux.HandleFunc("GET /api/patients", handlers.GetAllPatients)
	mux.HandleFunc("GET /api/patients/{id}", handlers.GetPatientByID)
	mux.HandleFunc("DELETE /api/patients/{id}", handlers.DeletePatient)

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Hospital Management API listening on port %s...", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
