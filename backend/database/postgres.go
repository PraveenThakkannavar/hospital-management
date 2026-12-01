package database

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
)

var DB *sql.DB

func InitPostgres() {
	host := getEnv("DB_HOST", "hospital-db")
	port := getEnv("DB_PORT", "5432")
	user := getEnv("DB_USER", "hospital_user")
	password := getEnv("DB_PASSWORD", "hospital_pass")
	dbname := getEnv("DB_NAME", "hospital_db")

	connStr := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname,
	)

	var err error
	// Retry loop to handle database startup latency
	for i := 1; i <= 10; i++ {
		DB, err = sql.Open("postgres", connStr)
		if err == nil {
			err = DB.Ping()
			if err == nil {
				log.Println("Connected to PostgreSQL successfully via DNS:", host)
				return
			}
		}
		log.Printf("Waiting for PostgreSQL (%d/10): %v", i, err)
		time.Sleep(2 * time.Second)
	}
	log.Fatalf("Could not connect to PostgreSQL: %v", err)
}

func getEnv(key, fallback string) string {
	if val, exists := os.LookupEnv(key); exists {
		return val
	}
	return fallback
}
