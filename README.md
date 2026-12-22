# Mahdieh Panel | پنل مهدیه

A modular, self-hosted control plane for managing Linux tunnel nodes.

## Foundation status
The API persists nodes in PostgreSQL. Agents can enroll using a single-use token that expires after 15 minutes, then use an individual per-node bearer credential for heartbeats. Token hashes, not plaintext tokens, are stored in the database.

This is still a development foundation: per-node credentials are not mTLS, the dashboard does not yet expose enrollment-token creation or license activation, and no tunnel engine is provisioned. Standard/Premium plan status and a signed-license activation API foundation are available, but a production license issuer and owner login/session layer are not yet implemented. Do not expose it publicly without HTTPS, production secret handling, and a security review.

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

## Plans and licensing

Every installation starts on the Standard plan. Premium is designed to unlock features on the same installation using an Ed25519-signed license; no second installer or reinstall is required. See [docs/PLANS-AND-LICENSING.md](docs/PLANS-AND-LICENSING.md) for the API, license format, and implementation status. Configure `LICENSE_PUBLIC_KEY` with the Base64 Ed25519 public key from the future license issuer; never put the private signing key in this repository or on panel servers.

## API
- `GET /healthz` — API and database health
- `GET /api/v1/plan` — current Standard/Premium entitlements and installation ID
- `POST /api/v1/license/activate` — activate a signed Premium license (admin Bearer token)
- `GET /api/v1/nodes` — list persisted nodes (admin token)
- `POST /api/v1/enrollment-tokens` — create a 15-minute, single-use enrollment token (admin token)
- `POST /api/v1/agent/enroll` — exchange enrollment token for a per-node credential
- `POST /api/v1/agent/heartbeat` — authenticated node heartbeat

See [docs/AGENT-ENROLLMENT.md](docs/AGENT-ENROLLMENT.md) for the enrollment flow and commands.
