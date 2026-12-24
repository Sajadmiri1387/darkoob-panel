# Darkoob Panel | پنل دارکوب

A modular, self-hosted control plane for managing Linux tunnel nodes.

## Implementation status
The API persists panel state in PostgreSQL. Agents enroll using a single-use token that expires after 15 minutes, then use an individual per-node bearer credential for heartbeats. Token hashes, not plaintext tokens, are stored in the database.

Implemented foundations include owner/admin login, node inventory, enrollment, per-node credentials, Linux CPU/RAM/network telemetry, dashboard summaries, signed-license verification, GRE tunnel pairing and interface provisioning, explicit destination routes, and ordered GRE failover with up to five backup tunnels. GRE route health checks and failover are Agent-driven. WireGuard, FRP, Backhaul, and TCP Forward are represented in the tunnel model/UI but their full end-to-end Agent deployment adapters are not yet implemented. Agent credentials are bearer tokens rather than mTLS certificates, and a production license issuer is not included. Use HTTPS, protect secrets, maintain database backups, and perform a security review before public production use.

## Components
- Go control-plane API
- Go Agent with one-time enrollment, persistent credential storage, and Linux CPU/RAM/network telemetry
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

The GitHub Pages build is a static preview only. Live management requires the Go API, PostgreSQL, HTTPS, and a configured owner account.

## Owner login

Set `OWNER_EMAIL` and `OWNER_PASSWORD` on first startup to bootstrap the owner account. The password must be at least 14 characters. The dashboard includes owner login and the Premium activation form. Sessions use HttpOnly cookies; set `COOKIE_SECURE=true` behind HTTPS. See [docs/OWNER-AUTH.md](docs/OWNER-AUTH.md) for details and production hardening requirements.

## Plans and licensing

Every installation starts on the Standard plan. Premium is designed to unlock features on the same installation using an Ed25519-signed license; no second installer or reinstall is required. See [docs/PLANS-AND-LICENSING.md](docs/PLANS-AND-LICENSING.md) for the API, license format, and implementation status. Configure `LICENSE_PUBLIC_KEY` with the Base64 Ed25519 public key from the future license issuer; never put the private signing key in this repository or on panel servers.

## API
- `GET /healthz` — API and database health
- `GET /api/v1/plan` — current Standard/Premium entitlements and installation ID
- `POST /api/v1/license/activate` — activate a signed Premium license (owner/admin session)
- `GET /api/v1/nodes` — list persisted nodes (owner/admin session)
- `POST /api/v1/nodes` — register a node
- `PATCH/DELETE /api/v1/nodes/{id}` — update or disable a node
- `GET /api/v1/summary` — node and tunnel summary
- `GET /api/v1/metrics` — latest Agent telemetry per node
- `GET /api/v1/events` — recent event feed
- `GET/POST /api/v1/tunnels` — list and save tunnel drafts
- `POST /api/v1/enrollment-tokens` — create a 15-minute, single-use enrollment token (owner/admin session)
- `POST /api/v1/agent/enroll` — exchange enrollment token for a per-node credential
- `POST /api/v1/agent/heartbeat` — authenticated node heartbeat

See [docs/AGENT-ENROLLMENT.md](docs/AGENT-ENROLLMENT.md) for the enrollment flow and commands.

## Linux Agent releases and installation

Publish the Agent workflow with tag `v0.8.0` or newer to build Linux amd64 and arm64 Agent binaries and publish SHA-256 checksums in GitHub Releases. Multi-backup GRE failover requires Agent v0.8.0 or newer; the installer and updater reject older releases. The installer verifies the downloaded checksum, creates a restricted system user, installs a systemd service, and stores the per-node credential under `/var/lib/darkoob-agent`.

Create a node in the dashboard and generate its one-time enrollment token. On the target Linux server, run the installer with these environment variables (replace the values; never paste a real token into public logs):

```bash
sudo env CONTROL_PLANE_URL="https://panel.example.com" NODE_ID="edge-ir-01" NODE_NAME="Iran Edge" ENROLLMENT_TOKEN="ONE_TIME_TOKEN" bash -c 'curl -fsSL https://raw.githubusercontent.com/Sajadmiri1387/darkoob-panel/main/scripts/install-agent.sh | bash'
```

The installer currently requires systemd, curl, and sha256sum. The API endpoint must be reachable over HTTPS. The enrollment token is consumed once; the Agent saves its node credential with restrictive permissions for subsequent service restarts.


## Updating an installed panel

On a server where the central panel was installed with `scripts/install-panel.sh`, update the application from the `main` branch with:

```bash
curl -fsSL https://raw.githubusercontent.com/Sajadmiri1387/darkoob-panel/main/scripts/update-panel.sh -o update-panel.sh
sudo bash update-panel.sh
```

The updater checks for local source edits, runs Go tests and vet, rebuilds the API and dashboard, restarts the service, and verifies `/healthz`. If the health check fails after deployment, it restores the previous executable and dashboard files. It does not modify the panel environment file or PostgreSQL data. Review the script before running it on a production server and take a database backup first.
