# Installation

This repository is a development foundation, not a production installer yet.

## Local API
```bash
cp .env.example .env
# Replace API_TOKEN with a strong random value.
docker compose up -d db
set -a; . ./.env; set +a
go run ./cmd/server
```

## Dashboard
```bash
cd web
npm install
npm run dev
```

## Agent prototype
The prototype requires CONTROL_PLANE_URL, NODE_TOKEN, NODE_ID, and NODE_NAME. It currently uses a shared development bearer-token mechanism and must not be used on public production networks. Production enrollment/mTLS is required before remote installation.
