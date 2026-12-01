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
