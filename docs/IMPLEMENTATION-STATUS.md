# Implementation status

This document distinguishes persisted control-plane features from operations that are not yet safe to claim as live.

## Implemented in the current foundation

- Dashboard infrastructure panels read the authenticated node and tunnel inventory; the dashboard, network view, and empty states do not seed or invent example servers, locations, routes, or health values. Registered nodes appear dynamically after creation/enrollment.
- Server registration can issue a single-use 15-minute Agent enrollment token scoped to one specific node; enrollment tokens cannot be used to enroll a different server.
- Owner-only user administration supports creating admin/operator/viewer accounts, changing non-owner roles, deleting users, and revoking their active sessions. Operators can manage infrastructure; viewers have read-only access; admins and owners retain administrative access.
- Tunnel drafts can be associated with an explicit source node, destination node, and protocol port where applicable; tunnel inventory returns those endpoint records for the network view. GRE drafts do not require a TCP/UDP port.

- Owner/admin session login with bcrypt password hashes and HttpOnly session cookie.
- Role gate for administrative operations: only owner and admin sessions are accepted. The server-side API_TOKEN remains an emergency/bootstrap credential and must never be embedded in browser assets.
- Single-use enrollment tokens with a 15-minute expiry; only SHA-256 token hashes are stored.
- Per-node bearer credentials; only credential hashes are stored by the control plane.
- Agent heartbeat and node inventory persisted in PostgreSQL.
- Linux Agent telemetry collection for CPU utilization, RAM usage, and cumulative RX/TX byte counters; latest samples are persisted and exposed to the authenticated dashboard.
- Checksum-verified Linux amd64/arm64 Agent release workflow and a restricted systemd installer; the first release still requires publishing a version tag.
- Editable product display name persisted per installation through owner/admin settings.
- Node registration, metadata update, disable operation, and credential revocation.
- Stale heartbeat display as offline after 90 seconds.
- Summary counts, recent event log API, and persistent tunnel draft records.
- Feature entitlement checks on tunnel draft creation; Premium engines are rejected unless the signed license includes the required feature.

## Not yet implemented

- Mutual TLS and automated node certificate rotation.
- Windows/macOS Agent installers and cross-platform telemetry.
- Tunnel engine adapters that validate, plan, apply, observe, health-check, and roll back real network configuration. Tunnel lifecycle controls currently manage endpoint-linked drafts only; they do not execute network changes.
- Latency and packet-loss probes between nodes, active route verification, and tunnel-specific health checks.
- Real-time bandwidth rates and historical traffic chart are now derived from successive Agent RX/TX counters; first samples correctly show no rate until a second sample is available.
- Multi-path routing, automatic failover, route rollback guards, and cluster load balancing.
- Port-forwarding rule lifecycle and firewall integration.
- Production license issuer, renewal, revocation, offline grace policy, and customer account portal.
- Full audit and security hardening including login throttling, MFA, recovery, and session management.

## API endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | /api/v1/summary | Persisted node/tunnel counts |
| GET | /api/v1/metrics | Latest Agent CPU, RAM, cumulative RX/TX counters, and measured rates derived from consecutive samples |
| GET | /api/v1/metrics/history?range=1h\|24h\|7d | Bucketed measured RX/TX rate history across reporting nodes |
| GET/PUT | /api/v1/settings | Read/update product display name |
| GET/POST | /api/v1/nodes | List and register nodes |
| PATCH/DELETE | /api/v1/nodes/{id} | Update or disable a node; delete revokes its agent credentials |
| POST | /api/v1/enrollment-tokens | Issue one-time enrollment token |
| POST | /api/v1/agent/enroll | Enroll an agent |
| POST | /api/v1/agent/heartbeat | Agent heartbeat |
| GET | /api/v1/events | Latest 100 control-plane events |
| GET/POST | /api/v1/tunnels | List or save tunnel drafts |\n| PATCH/DELETE | /api/v1/tunnels/{id} | Edit or delete draft tunnels; active tunnels are protected |
| GET | /api/v1/plan | Current entitlements |
| POST | /api/v1/license/activate | Activate a signed license |

## Agent deployment status

The installer requires systemd, HTTPS access to the API, curl, and sha256sum. It downloads the latest GitHub Release and verifies SHA-256 before installation. Agent bearer credentials are stored with restrictive file permissions and reused after restart. These credentials are not mTLS certificates.

## Tunnel draft safety

A saved tunnel is draft, not active. Saving a draft does not install routes, create interfaces, change firewall rules, or restart network services. The panel must not mark a tunnel active until a compatible engine adapter confirms observed state. Premium feature checks are enforced by the API, not only by the UI.
