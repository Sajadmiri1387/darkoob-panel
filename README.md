# Mahdieh Panel | پنل مهدیه

A modular, self-hosted control plane for managing Linux tunnel nodes.

## Foundation status
The API persists nodes in PostgreSQL. Agents can enroll using a single-use token that expires after 15 minutes, then use an individual per-node bearer credential for heartbeats. Token hashes, not plaintext tokens, are stored in the database.

This is still a development foundation: per-node credentials are not mTLS, the dashboard does not yet expose enrollment-token creation, and no tunnel engine is provisioned. Do not expose it publicly without HTTPS, production secret handling, and a security review.

## Components
- Go control-plane API
- Go agent with one-time enrollment and heartbeat
- React + TypeScript RTL dashboard shell
- PostgreSQL schema and startup migration
- Docker Compose for local PostgreSQL

## Local development
1. Start PostgreSQL: `docker compose up -d db`
2. Copy `.env.example` to `.env`; set a strong random `API_TOKEN`.
3. Ensure `DATABASE_URL` points to your local PostgreSQL instance.
4. Run: `go mod tidy`
5. Start API: `go run ./cmd/server`
6. Create an enrollment token using `POST /api/v1/enrollment-tokens` with the admin Bearer token.
7. Start the dashboard: `cd web && npm install && npm run dev`

## API
- `GET /healthz` — API and database health
- `GET /api/v1/nodes` — list persisted nodes (admin token)
- `POST /api/v1/enrollment-tokens` — create a 15-minute, single-use enrollment token (admin token)
- `POST /api/v1/agent/enroll` — exchange enrollment token for a per-node credential
- `POST /api/v1/agent/heartbeat` — authenticated node heartbeat

See [docs/AGENT-ENROLLMENT.md](docs/AGENT-ENROLLMENT.md) for the enrollment flow and commands.
