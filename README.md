# Mahdieh Panel | پنل مهدیه

A modular, self-hosted control plane for managing Linux tunnel nodes.

> Foundation scaffold: the API and UI are an initial development baseline. Tunnel provisioning is intentionally not enabled until the node identity, authorization, routing, and rollback layers have been tested.

## Components
- `cmd/server`: Go HTTP API
- `cmd/agent`: Go node agent (initial heartbeat client)
- `web`: React + TypeScript dashboard
- `migrations`: PostgreSQL schema
- `deploy`: local development and container deployment

## Requirements
- Go 1.23+
- Node.js 22+
- Docker Compose v2 (for PostgreSQL)
- Linux for the agent runtime

## Local development
1. Start PostgreSQL: `docker compose up -d db`
2. Copy `.env.example` to `.env` and set a long random `API_TOKEN`.
3. Start the API: `go run ./cmd/server`
4. Start the dashboard: `cd web && npm install && npm run dev`
5. Check: `curl http://localhost:8080/healthz`

The initial API stores nodes in memory. PostgreSQL schema is included, but persistence is a next implementation step.

## Security notes
- Do not expose the development API directly to the Internet.
- Replace the development bearer token with per-node mTLS identities before production.
- Never commit `.env`, private keys, node tokens, or production configuration.
- Tunnel configuration and privileged network operations are not enabled in this foundation release.

## Roadmap
- [x] Repository foundation and API skeleton
- [x] Agent heartbeat prototype
- [x] Dashboard shell and node overview
- [x] PostgreSQL initial schema
- [ ] Persistent repositories and migrations runner
- [ ] Enrollment tokens and mTLS
- [ ] WireGuard adapter
- [ ] GRE / FRP / Backhaul adapters
- [ ] Benchmarking, routing policy, and safe failover
