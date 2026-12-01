package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"hospital-management/cache"
	"hospital-management/database"
)

type Patient struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Age       int       `json:"age"`
	Gender    string    `json:"gender"`
	Diagnosis string    `json:"diagnosis"`
	CreatedAt time.Time `json:"created_at"`
}

// HealthCheck verifies API, DB, and Redis connectivity
func HealthCheck(w http.ResponseWriter, r *http.Request) {
	if err := database.DB.Ping(); err != nil {
		http.Error(w, `{"status":"unhealthy","db":"down"}`, http.StatusServiceUnavailable)
		return
	}
	if _, err := cache.RDB.Ping(cache.Ctx).Result(); err != nil {
		http.Error(w, `{"status":"unhealthy","redis":"down"}`, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"healthy","db":"up","redis":"up"}`))
}

// CreatePatient registers a new patient in PostgreSQL
func CreatePatient(w http.ResponseWriter, r *http.Request) {
	var p Patient
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, `{"error":"Invalid JSON payload"}`, http.StatusBadRequest)
		return
	}

	query := `INSERT INTO patients (name, age, gender, diagnosis) 
	          VALUES ($1, $2, $3, $4) RETURNING id, created_at`
	err := database.DB.QueryRow(query, p.Name, p.Age, p.Gender, p.Diagnosis).Scan(&p.ID, &p.CreatedAt)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err), http.StatusInternalServerError)
		return
	}

	// Invalidate list cache
	cache.RDB.Del(cache.Ctx, "patients:all")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(p)
}

// GetAllPatients lists all patients (with Redis caching)
func GetAllPatients(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// 1. Check Redis Cache
	cached, err := cache.RDB.Get(cache.Ctx, "patients:all").Result()
	if err == nil {
		w.Header().Set("X-Cache", "HIT")
		w.Write([]byte(cached))
		return
	}

	// 2. Query PostgreSQL on Cache Miss
	rows, err := database.DB.Query("SELECT id, name, age, gender, diagnosis, created_at FROM patients ORDER BY id ASC")
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	patients := []Patient{}
	for rows.Next() {
		var p Patient
		if err := rows.Scan(&p.ID, &p.Name, &p.Age, &p.Gender, &p.Diagnosis, &p.CreatedAt); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err), http.StatusInternalServerError)
			return
		}
		patients = append(patients, p)
	}

	jsonBytes, _ := json.Marshal(patients)
	cache.RDB.Set(cache.Ctx, "patients:all", jsonBytes, 30*time.Second)

	w.Header().Set("X-Cache", "MISS")
	w.Write(jsonBytes)
}

// GetPatientByID retrieves a single patient (demonstrates Redis Cache HIT vs MISS)
func GetPatientByID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, `{"error":"Invalid patient ID"}`, http.StatusBadRequest)
		return
	}

	cacheKey := fmt.Sprintf("patient:%d", id)

	// 1. Check Redis
	if cached, err := cache.RDB.Get(cache.Ctx, cacheKey).Result(); err == nil {
		w.Header().Set("X-Cache", "HIT")
		w.Write([]byte(cached))
		return
	}

	// 2. Fallback to PostgreSQL
	var p Patient
	query := "SELECT id, name, age, gender, diagnosis, created_at FROM patients WHERE id = $1"
	err = database.DB.QueryRow(query, id).Scan(&p.ID, &p.Name, &p.Age, &p.Gender, &p.Diagnosis, &p.CreatedAt)
	if err == sql.ErrNoRows {
		http.Error(w, `{"error":"Patient not found"}`, http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err), http.StatusInternalServerError)
		return
	}

	jsonBytes, _ := json.Marshal(p)
	cache.RDB.Set(cache.Ctx, cacheKey, jsonBytes, 60*time.Second)

	w.Header().Set("X-Cache", "MISS")
	w.Write(jsonBytes)
}

// DeletePatient removes a patient and evicts Redis keys
func DeletePatient(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, `{"error":"Invalid patient ID"}`, http.StatusBadRequest)
		return
	}

	res, err := database.DB.Exec("DELETE FROM patients WHERE id = $1", id)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err), http.StatusInternalServerError)
		return
	}
	rowsAffected, _ := res.RowsAffected()
	if rowsAffected == 0 {
		http.Error(w, `{"error":"Patient not found"}`, http.StatusNotFound)
		return
	}

	// Evict cache entries
	cache.RDB.Del(cache.Ctx, fmt.Sprintf("patient:%d", id), "patients:all")

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"message":"Patient deleted successfully"}`))
}
