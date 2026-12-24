# Installation

## Install the central Darkoob Panel on Ubuntu

The interactive installer deploys the **central control plane** (Go API, PostgreSQL, compiled React dashboard, and Caddy reverse proxy). It is separate from `scripts/install-agent.sh`, which is only for enrolling remote tunnel nodes.

Supported operating systems: Ubuntu 22.04 and 24.04 on amd64 or arm64, with systemd.

Run as root:

```bash
curl -fsSL https://raw.githubusercontent.com/Sajadmiri1387/darkoob-panel/main/scripts/install-panel.sh -o install-panel.sh
sudo bash install-panel.sh
```

The installer asks whether a domain is available. With a domain, point its DNS A record to this server and allow inbound TCP ports 80 and 443; Caddy obtains and renews the HTTPS certificate. Without a domain, the installer requires explicit confirmation and uses plain HTTP on the public IP. Do not use the HTTP/IP mode for public production access.

It then creates the owner account automatically or accepts an email and password (minimum 14 characters). The final screen displays the login URL and credentials. A copy is saved in `/root/darkoob-panel-credentials.txt` with mode 0600. The random URL path is an additional obscurity layer, not a replacement for password authentication. Keep the URL private.

The installer refuses to overwrite an existing Darkoob installation. It creates a dedicated PostgreSQL database and restricted system service, keeps the API bound to localhost, and configures Caddy to serve the dashboard only at the generated login path. API routes remain available to the dashboard and are protected by the application session/authorization checks.

## Updating an existing central panel

The central panel updater is separate from the remote-node Agent updater. On an existing installation, download and run:

```bash
curl -fsSL https://raw.githubusercontent.com/Sajadmiri1387/darkoob-panel/main/scripts/update-panel.sh -o update-panel.sh
sudo bash update-panel.sh
```

It checks for local source edits, runs Go tests and vet, rebuilds the API and dashboard, restarts the service, and verifies the local health endpoint. If the post-deploy health check fails, it restores the previous API binary and dashboard. It preserves `/etc/darkoob-panel/panel.env` and PostgreSQL data. Back up PostgreSQL before production updates.

## Updating remote Agents

After publishing Agent release `v0.8.0` or newer, run on each enrolled node:

```bash
curl -fsSL https://raw.githubusercontent.com/Sajadmiri1387/darkoob-panel/main/scripts/update-agent.sh -o update-agent.sh
sudo bash update-agent.sh
```

The updater verifies the release checksum and refuses Agent releases older than v0.8.0. Multi-backup GRE failover requires v0.8.0 or newer.

Useful commands:

```bash
systemctl status darkoob-panel caddy postgresql
journalctl -u darkoob-panel -f
cat /root/darkoob-panel-credentials.txt
```

## Local development

```bash
cp .env.example .env
docker compose up -d db
go mod tidy
set -a
. ./.env
set +a
go run ./cmd/server
```

In another terminal:

```bash
cd web
npm install
npm run dev
```

The API applies the initial PostgreSQL schema on startup. The GitHub Pages build is a static preview only; live management requires the Go API, PostgreSQL, and a reachable deployment.

## Remote node Agent

Use `scripts/install-agent.sh` only on a remote Linux node after creating that node and generating a one-time enrollment token in the central panel. The Agent installer is not the central panel installer.
