# 🏥 Mini Hospital Management System — Multi-Container Docker Architecture

> **A production-grade, multi-tier containerized Hospital Management System** built to demonstrate core Docker internals, network segmentation, embedded DNS service discovery, Cache-Aside caching, persistent storage orchestration, and reverse-proxy routing on Linux.

[![Go Version](https://img.shields.io/badge/Go-1.23-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17--alpine-4169E1?style=flat-square&logo=postgresql&logoColor=white)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/Redis-7--alpine-DC382D?style=flat-square&logo=redis&logoColor=white)](https://redis.io/)
[![Nginx](https://img.shields.io/badge/Nginx-1.27--alpine-009639?style=flat-square&logo=nginx&logoColor=white)](https://nginx.org/)
[![Docker Compose](https://img.shields.io/badge/Docker_Compose-Multi--Container-2496ED?style=flat-square&logo=docker&logoColor=white)](https://docs.docker.com/compose/)

---

## 📑 Table of Contents

1. [System Architecture & Network Topology](#-system-architecture--network-topology)
2. [End-to-End Request & Caching Flows](#-end-to-end-request--caching-flows)
3. [Container Lifecycle & Startup Orchestration](#-container-lifecycle--startup-orchestration)
4. [Technology Stack & Container Specifications](#-technology-stack--container-specifications)
5. [Directory Layout](#-directory-layout)
6. [Quick Start & Deployment](#-quick-start--deployment)
7. [REST API Reference](#-rest-api-reference)
8. [Hands-On Docker Labs & Verification](#-hands-on-docker-labs--verification)
9. [Security & Production Engineering Highlights](#-security--production-engineering-highlights)

---

## 🏗️ System Architecture & Network Topology

This system implements a **zero-trust, dual-network bridge architecture**. Only `hospital-nginx` publishes port `80` to the Ubuntu host interface (`0.0.0.0:80`). The database (`5432`) and cache (`6379`) tiers sit inside an `internal: true` bridge network (`backend-network`), preventing both external host access and lateral movement from the reverse proxy tier.

```mermaid
flowchart TB
    subgraph Host["🖥️ Ubuntu Linux Host (localhost)"]
        Browser["🌐 Web Browser / curl Client"]
        BindNginx["📄 ./nginx/nginx.conf (:ro)"]
        BindUI["📄 ./frontend/index.html (:ro)"]
        NamedVol[("💾 Docker Named Volume<br/>postgres-data")]
    end

    Browser ==>|"HTTP :80"| Nginx

    subgraph FrontendNet["🔵 Network 1: frontend-network (User-Defined Bridge | DNS: 127.0.0.11)"]
        Nginx["🛡️ hospital-nginx<br/>Nginx 1.27-alpine<br/>Port 80:80"]
        API_FE["⚙️ hospital-api (eth0)<br/>Go 1.23 REST API<br/>Port 8080 (Internal)"]

        Nginx -->|"GET / → Static HTML"| Nginx
        Nginx -->|"Proxy /api/* & /health"| API_FE
    end

    subgraph BackendNet["🔒 Network 2: backend-network (Internal Bridge | internal: true | DNS: 127.0.0.11)"]
        API_BE["⚙️ hospital-api (eth1)<br/>Dual-Homed Bridge Interface"]
        Redis[("⚡ hospital-redis<br/>Redis 7-alpine<br/>Port 6379 (Internal)")]
        Postgres[("🗄️ hospital-db<br/>PostgreSQL 17-alpine<br/>Port 5432 (Internal)")]

        API_BE <-->|"TCP :6379<br/>GET / SET / DEL"| Redis
        API_BE <-->|"TCP :5432<br/>Connection Pool"| Postgres
    end

    BindNginx -.->|"Read-Only Mount"| Nginx
    BindUI -.->|"Read-Only Mount"| Nginx
    API_FE ===|"Same Container<br/>2 Virtual NICs"| API_BE
    Postgres ===|"Persistent Storage"| NamedVol
```

### Key Architectural Guarantees
* **Dual-Homed API Gateway (`hospital-api`):** Attached to both `frontend-network` (`eth0`) and `backend-network` (`eth1`), acting as the sole controlled bridge between web traffic and data persistence.
* **Strict Network Segmentation:** `hospital-nginx` cannot resolve or ping `hospital-db` or `hospital-redis` because Docker's embedded DNS server (`127.0.0.11`) isolates name resolution per bridge network.
* **No Exposed Data Ports:** Neither PostgreSQL nor Redis maps ports to the host (`ports:` omitted), eliminating direct host-level port exposure.

---

## 🔄 End-to-End Request & Caching Flows

### 1. Read Path — Cache-Aside Strategy (`GET /api/patients`)

```mermaid
sequenceDiagram
    autonumber
    actor Client as 🌐 Browser / curl
    participant Nginx as 🛡️ hospital-nginx (:80)
    participant API as ⚙️ hospital-api (:8080)
    participant Redis as ⚡ hospital-redis (:6379)
    participant DB as 🗄️ hospital-db (:5432)

    Client->>Nginx: GET /api/patients
    Nginx->>API: Forward HTTP Request (X-Real-IP, Host)
    API->>Redis: GET patients:all

    alt Cache HIT (Key exists & TTL valid)
        Redis-->>API: Serialized JSON Array
        API-->>Nginx: 200 OK + Header [X-Cache: HIT]
    else Cache MISS (Key expired or absent)
        Redis-->>API: nil (Cache Miss)
        API->>DB: SELECT id, name, age, gender, diagnosis FROM patients ORDER BY id
        DB-->>API: Result Rows
        API->>Redis: SET patients:all <JSON> EX 30
        API-->>Nginx: 200 OK + Header [X-Cache: MISS]
    end

    Nginx-->>Client: HTTP 200 JSON Response
```

### 2. Write & Invalidation Path (`POST` / `DELETE`)

```mermaid
flowchart LR
    Req["POST /api/patients<br/>or DELETE /api/patients/{id}"] --> Nginx["hospital-nginx"]
    Nginx --> API["hospital-api"]
    API -->|"1. INSERT / DELETE"| PG[("hospital-db<br/>(PostgreSQL 17)")]
    PG -->|"2. Commit Confirmed"| API
    API -->|"3. DEL patients:all & patient:{id}"| Redis[("hospital-redis<br/>(Cache Invalidated)")]
    Redis -->|"4. Return 201 / 200"| Resp["Next GET triggers fresh DB read"]
```

---

## ⏱️ Container Lifecycle & Startup Orchestration

`docker-compose.yml` enforces deterministic startup ordering using `depends_on` paired with native health checks (`condition: service_healthy`), preventing the Go API from crashing due to race conditions while PostgreSQL initializes its data directory.

```mermaid
stateDiagram-v2
    [*] --> DatabaseInit: docker compose up -d
    [*] --> RedisInit: docker compose up -d

    state DatabaseInit {
        [*] --> PostgresStarting
        PostgresStarting --> PostgresHealthy: pg_isready -U hospital_user
    }

    state RedisInit {
        [*] --> RedisStarting
        RedisStarting --> RedisHealthy: redis-cli ping == PONG
    }

    PostgresHealthy --> BackendStarting
    RedisHealthy --> BackendStarting

    state BackendStarting {
        [*] --> GoAPIBoot: Connects DB Pool & Redis
        GoAPIBoot --> GoAPIHealthy: GET /health == 200 OK
    }

    GoAPIHealthy --> NginxProxyLive: Starts Port 80 Listener
    NginxProxyLive --> [*]
```

---

## 🧰 Technology Stack & Container Specifications

| Tier | Service Name | Container Name | Base Image | Internal Port | Host Port | Storage / Mounts |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Edge Proxy & UI** | `nginx` | `hospital-nginx` | `nginx:1.27-alpine` | `80/tcp` | `80` | `./nginx/nginx.conf` (`ro`), `./frontend` (`ro`) |
| **Application API** | `backend` | `hospital-api` | `alpine:3.20` (Multi-stage) | `8080/tcp` | *None* | Stateless binary (`/app/hospital-app`) |
| **Primary Database** | `database` | `hospital-db` | `postgres:17-alpine` | `5432/tcp` | *None* | Named volume `postgres-data`, `./database/init.sql` (`ro`) |
| **In-Memory Cache** | `redis` | `hospital-redis` | `redis:7-alpine` | `6379/tcp` | *None* | Ephemeral in-memory store |

---

## 📂 Directory Layout

```text
hospital-management/
├── backend/
│   ├── Dockerfile              # 2-stage build: golang:1.23-alpine -> non-root alpine:3.20
│   ├── go.mod                  # Go module definition & dependencies
│   ├── go.sum                  # Cryptographic dependency checksums
│   ├── main.go                 # HTTP router, graceful shutdown, health endpoint
│   ├── handlers/
│   │   └── patient.go          # CRUD REST controllers & Cache-Aside orchestration
│   ├── database/
│   │   └── postgres.go         # PostgreSQL driver initialization & SQL queries
│   └── cache/
│       └── redis.go            # Redis client setup & TTL helper methods
├── database/
│   └── init.sql                # Auto-executed schema creation & initial seed records
├── frontend/
│   └── index.html              # Responsive single-page dashboard & live cache badge
├── nginx/
│   └── nginx.conf              # Reverse proxy rules, upstream definition, static server
├── docker-compose.yml          # Complete service, network, volume & healthcheck definitions
├── .dockerignore               # Excludes host artifacts from Docker build context
├── .gitignore                  # Excludes compiled binaries & local environment files
└── README.md                   # Project architecture & operations documentation
```

---

## 🚀 Quick Start & Deployment

### Prerequisites
* **Docker Engine** `24.0+` and **Docker Compose v2** (`docker compose version`)
* **Linux / Ubuntu** (or WSL2 / macOS with Docker Desktop)

### 1. Clone the Repository
```bash
git clone git@github.com:PraveenThakkannavar/hospital-management.git
cd hospital-management
```

### 2. Build Images & Launch All Containers
```bash
docker compose up -d --build
```

### 3. Verify All Services Are Healthy
```bash
docker compose ps
```
> **Expected Output:** `hospital-db`, `hospital-redis`, and `hospital-api` report `(healthy)`, and `hospital-nginx` is `Up` on `0.0.0.0:80->80/tcp`.

### 4. Access the Application
* **Web Dashboard GUI:** Open **`http://localhost`** in your browser.
* **Health Check Endpoint:**
  ```bash
  curl -i http://localhost/health
  ```

---

## 📡 REST API Reference

All external requests enter through Nginx on port `80` and are reverse-proxied to `hospital-api:8080`.

| Method | Endpoint | Description | Cache Behavior |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Verifies Go API, PostgreSQL, and Redis liveness | Bypassed (`200 OK` / `503`) |
| `GET` | `/api/patients` | Retrieves all registered patients ordered by ID | Checks `patients:all` (`30s` TTL) |
| `GET` | `/api/patients/{id}` | Retrieves a single patient record by numeric ID | Checks `patient:{id}` (`60s` TTL) |
| `POST` | `/api/patients` | Registers a new patient record | Invalidates `patients:all` |
| `DELETE` | `/api/patients/{id}` | Deletes a patient record by ID | Invalidates `patients:all` & `patient:{id}` |

### Example `curl` Operations

#### Register a New Patient (`POST`)
```bash
curl -i -X POST http://localhost/api/patients \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Priya Nair",
    "age": 29,
    "gender": "Female",
    "diagnosis": "Migraine"
  }'
```

#### Observe Redis Cache Transition (`MISS` → `HIT`)
```bash
# First request fetches from PostgreSQL
curl -s -D - http://localhost/api/patients -o /dev/null | grep X-Cache
# Output: X-Cache: MISS

# Second request within 30s serves directly from Redis
curl -s -D - http://localhost/api/patients -o /dev/null | grep X-Cache
# Output: X-Cache: HIT
```

#### Delete a Patient Record (`DELETE`)
```bash
curl -i -X DELETE http://localhost/api/patients/2
```

---

## 🧪 Hands-On Docker Labs & Verification

Run these operational drills to validate Docker's core primitives on your live stack:

### Lab 1: Network Isolation & Embedded DNS (`127.0.0.11`)
```bash
# 1. Confirm Nginx can resolve the Go API on frontend-network
docker exec hospital-nginx ping -c 2 hospital-api

# 2. Confirm Nginx CANNOT resolve or reach PostgreSQL on backend-network
docker exec hospital-nginx ping -c 2 hospital-db
# Expected: ping: bad address 'hospital-db'

# 3. Simulate a backend network partition and test health recovery
docker network disconnect hospital-management_backend-network hospital-api
curl -i http://localhost/health   # Returns HTTP 503 Service Unavailable
docker network connect hospital-management_backend-network hospital-api
curl -i http://localhost/health   # Immediately recovers to HTTP 200 OK
```

### Lab 2: Volume Durability Across Container Destruction
```bash
# 1. Destroy the PostgreSQL container completely
docker stop hospital-db && docker rm hospital-db

# 2. Recreate the database container (re-attaches postgres-data volume)
docker compose up -d database

# 3. Verify all previously registered patients remain intact
curl -s http://localhost/api/patients
```

### Lab 3: Non-Root Runtime & Multi-Stage Image Inspection
```bash
# 1. Confirm the Go binary runs as unprivileged user (appuser), not root
docker exec hospital-api id

# 2. Inspect image layers and minimal footprint
docker history hospital-management-backend
```

---

## 🛡️ Security & Production Engineering Highlights

* **Multi-Stage Compilation:** Separates the `golang:1.23-alpine` build environment from the `alpine:3.20` runtime image, stripping compilers and build caches to reduce image size and attack surface.
* **Least-Privilege Execution:** Creates a dedicated non-root system user (`appuser`) inside the backend image so application processes never run as `UID 0`.
* **Immutable Configuration Mounts:** Mounts `nginx.conf`, `frontend/index.html`, and `init.sql` with the `:ro` (read-only) flag so compromised containers cannot tamper with host configuration files.
* **Zero-Exposure Data Tier:** Enforces network-level isolation via `internal: true` on `backend-network`, ensuring database and cache traffic never leaves the internal Docker bridge.
