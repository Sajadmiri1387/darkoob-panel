# Mahdieh Panel | پنل مهدیه

A modular, self-hosted control plane for managing Linux tunnel nodes.

## Foundation status
The API now persists node registrations and heartbeats in PostgreSQL. The dashboard is an initial UI shell. Agent enrollment still uses a shared development bearer token; do not expose this version to the public Internet or use it for production node management.

## Components
- Go control-plane API
- Go agent heartbeat prototype
- React + TypeScript RTL dashboard
- PostgreSQL schema and startup migration
- Docker Compose for local PostgreSQL

## Local development
1. Start PostgreSQL: `docker compose up -d db`
2. Copy `.env.example` to `.env`; set a strong random `API_TOKEN`.
3. Ensure `DATABASE_URL` points to your local PostgreSQL instance.
4. Run: `go mod tidy`
5. Start API: `go run ./cmd/server`
6. Start dashboard: `cd web && npm install && npm run dev`
7. Check API and database: `curl http://localhost:8080/healthz`

## API
- `GET /healthz` — API and database health
- `GET /api/v1/nodes` — list persisted nodes (Bearer token required)
- `POST /api/v1/agent/heartbeat` — upsert a node heartbeat (Bearer token required)

## Security
The current shared bearer token is a development-only mechanism. Before production, implement one-time short-lived enrollment, per-node mTLS credentials, RBAC, audit logs, and a restricted privileged executor. No tunnel configuration is applied by this release.
