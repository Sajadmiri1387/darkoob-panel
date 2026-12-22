# Installation

This is a development foundation, not a production installer.

## Local API and database
```bash
cp .env.example .env
# Change API_TOKEN to a long random secret.
docker compose up -d db
go mod tidy
set -a
. ./.env
set +a
go run ./cmd/server
```

The API checks PostgreSQL connectivity and applies the initial schema on startup. Node heartbeats are persisted in the `nodes` table.

## Dashboard
```bash
cd web
npm install
npm run dev
```

## Agent prototype
The agent requires CONTROL_PLANE_URL, NODE_TOKEN, NODE_ID, and NODE_NAME. It currently uses a shared development bearer-token mechanism. Do not run it on public production networks. The next security milestone is one-time enrollment and per-node mTLS credentials.
