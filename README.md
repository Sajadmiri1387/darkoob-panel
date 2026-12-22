# Darkoob Panel | پنل دارکوب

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

## Local development (Windows PowerShell or Linux/macOS)
1. Install Go 1.23+, Node.js 20+, npm, and Docker Desktop / Docker Engine.
2. Start PostgreSQL: `docker compose up -d db`.
3. Set the API environment variables in the terminal that will run the backend:
   - PowerShell: `$env:API_TOKEN = "replace-with-a-long-random-secret"`
   - PowerShell: `$env:DATABASE_URL = "postgres://tunnel:tunnel_dev_only@localhost:5432/tunnel_platform?sslmode=disable"`
   - PowerShell: `$env:OWNER_EMAIL = "owner@example.com"`
   - PowerShell: `$env:OWNER_PASSWORD = "use-a-unique-password-of-at-least-14-characters"`
   - Linux/macOS: `export API_TOKEN="replace-with-a-long-random-secret"`
   - Linux/macOS: `export DATABASE_URL="postgres://tunnel:tunnel_dev_only@localhost:5432/tunnel_platform?sslmode=disable"`
   - Linux/macOS: `export OWNER_EMAIL="owner@example.com"`
   - Linux/macOS: `export OWNER_PASSWORD="use-a-unique-password-of-at-least-14-characters"`
4. From the repository root, run `go mod tidy` and `go run ./cmd/server`. The API listens on `http://localhost:8080`.
5. In a second terminal, run `cd web`, `npm install`, then `npm run dev`.
6. Open `http://localhost:5173`. Vite proxies `/api` and `/healthz` to the local Go API.
7. To stop the database, run `docker compose down` (data remains in the named volume).

The dashboard is a development preview. It currently shows the plan card and foundation UI; owner login, live node-management screens, and the customer license activation workflow are not complete yet.

## Owner login

Set `OWNER_EMAIL` and `OWNER_PASSWORD` on first startup to bootstrap the owner account. The password must be at least 14 characters. The dashboard includes owner login and the Premium activation form. Sessions use HttpOnly cookies; set `COOKIE_SECURE=true` behind HTTPS. See [docs/OWNER-AUTH.md](docs/OWNER-AUTH.md) for details and production hardening requirements.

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
