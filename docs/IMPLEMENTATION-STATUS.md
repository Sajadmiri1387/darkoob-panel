# Darkoob Panel — implementation status

This document reflects the code on feature/saanei-multi-panel; it is not deployed to production until the pull request is merged and installed. It distinguishes implemented control-plane behavior from protocol engines and operational capabilities that are still pending. A successful CI run is not proof of a live two-server deployment.

## Implemented foundation

- Dark Persian RTL dashboard with authenticated owner/admin/operator/viewer roles.
- PostgreSQL-backed node inventory, one-time node enrollment, Linux Agent heartbeats, CPU/RAM and cumulative network counters.
- Product display-name setting and signed feature entitlements.
- Partner/reseller workspace: dedicated partner role and login, account enable/disable and password reset, node/tunnel quotas, explicit resource grants, partner-owned tunnel operations, and metrics scoped to assigned nodes. Billing includes partner-specific price lists, customer records, transactional sales, wallet debits, commission accrual and admin-recorded payouts, wallet adjustments, immutable sale snapshots, per-customer reports, and a timestamped ledger for every wallet/sale/payout change.
- Multi-panel Saanei / 3X-UI connections: encrypted credentials (AES-256-GCM), CSRF-aware session login, connection checks, inbound create/edit/enable/disable/delete, client create/edit/enable/disable/renew/delete, per-client traffic view/reset, and subscription-link retrieval. Inbound advanced settings are edited through a validated JSON editor; protocol-specific TLS/REALITY configuration still requires correct panel-specific values.
- Owner-only user administration, session revocation, node disable and credential revocation.
- Single-use, 15-minute pairing codes; only pairing-code hashes are persisted.
- Tunnel endpoint pairing with explicit Iran-side and outside-side node records.
- GRE over IPv4: typed two-sided apply, point-to-point /31 addressing validation, two-sided ICMP verification, rollback on failure, and observed lifecycle states.
- WireGuard over IPv4: two-sided local key generation, public-key exchange, typed interface/peer configuration, fresh-handshake verification, two-sided rollback, and local configuration persistence for Agent/host restart recovery; private keys remain on their respective Agents.
- TCP Forward: Iran-side TCP listener proxies accepted streams to the paired outside node's registered public IPv4 and configured destination port; typed apply/rollback commands, persistent local recovery state, and lifecycle acknowledgement.
- Explicit IPv4 destination routes through a dedicated policy-routing table; default-route changes are blocked and route ownership markers are checked before modification/removal.
- Ordered GRE backup paths (up to five), periodic bounded peer probes, automatic primary/backup selection, and persisted failover state/events.
- Linux Agent command protocol uses a closed allow-list of typed operations; arbitrary shell commands are not accepted.
- Agent updater verifies SHA-256, rejects releases older than v0.10.0, preserves the existing node credential, and restores the previous binary if the service fails after update.
- Panel installer provisions a dedicated PostgreSQL role/database and restricted systemd service; it avoids overwriting an existing Caddy installation.
- Panel updater runs tests/builds, backs up the previous binary/dashboard, health-checks the restarted service, and rolls back on failed health checks.

## Implemented GRE scope and important limits

- GRE requires Linux, IPv4 public addresses, `iproute2`, `iputils-ping`, and Agent capabilities `CAP_NET_ADMIN` and `CAP_NET_RAW`.
- Both public endpoints and their provider firewalls must allow IP protocol 47. ICMP echo request/reply must work through the GRE interface for peer verification.
- Tunnel endpoint addresses must be the two distinct addresses of one IPv4 /31 point-to-point subnet.
- An active GRE tunnel means both Agents applied the interface and both peer probes succeeded at activation time. It does not mean application traffic or the default route is redirected.
- Explicit destination routes are installed on the Iran-side node only, via a dedicated routing table. The outside node must already route the destination network appropriately.
- Failover applies to explicitly configured destination routes with GRE backup paths. It does not provide default-route failover, load balancing, or a full cluster control plane.
- Failover checks are scheduled when the Iran-side Agent polls the control plane; they are not an independent always-running server-side scheduler. A disconnected Agent cannot execute a failover.
- GRE has no TCP/UDP port; it uses IP protocol 47.

## Not yet implemented

- A complete compatibility matrix for every older/custom 3X-UI fork, direct TOTP-code login (2FA-enabled panels can use encrypted Bearer API-token mode), detailed client traffic history aggregation, automatic per-panel usage synchronization, and inbound/client CRUD acceptance tests against real panels. Client API mutations target current /panel/api/clients/* endpoints and fall back to legacy inbound-scoped endpoints on HTTP 404/405; unusual custom forks still require live verification.
- FRP, Backhaul, Xray, and SSH tunnel adapters. Their current UI/configuration/entitlement entries must not be interpreted as live engine support.
- TCP Forward firewall automation, port ranges, UDP forwarding, original client-IP preservation, and automated health checks for the destination application.
- GRE carrier variants such as WSS encapsulation, 6to4, 4in6, and IPv6 GRE.
- Mutual TLS node identity, certificate rotation, MFA, login throttling, CSRF hardening review, and full security audit.
- Windows/macOS Agents and installers.
- Latency, jitter, packet-loss, MTU and throughput diagnostics beyond bounded ICMP reachability checks.
- Automatic panel-side reconciliation of a WireGuard tunnel whose startup recovery fails; the Agent currently logs a recovery warning and needs operator inspection.
- Partner customer subscription lifecycle, recurring billing automation, automated commission transfer/payout integration, full encrypted backup/restore, customer plans/usage ledger, Telegram/webhook notifications, CLI, and audited restricted terminal.
- Production license issuer, renewal/revocation service, offline grace policy, and customer portal.

## Operational release gates

1. Publish the Agent release tag `v0.10.0` from GitHub Actions → Release Agent, then confirm the release contains Linux amd64, Linux arm64, and SHA256SUMS assets.
2. Install/update the panel on a clean supported Ubuntu server and confirm `/healthz`, login, database migrations, and the secret login path.
3. Install/update Agent on two real Linux nodes; verify service capabilities and fresh heartbeats on both.
4. Permit GRE protocol 47 and ICMP in both host/provider firewalls; create a test /31 GRE tunnel and confirm both sides become active only after verification.
5. Permit the configured WireGuard UDP port on both host/provider firewalls; update both Agents to v0.10.0, create a test tunnel, and confirm fresh handshakes on both sides.
6. For TCP Forward, allow the selected inbound TCP port on the Iran node and allow the target service port on the outside node from the Iran public IP; verify data relay, restart recovery, and acknowledged removal.
7. Add a test destination route, verify traffic reaches the intended outside-side network, then test primary failure, backup activation, primary recovery, and both-paths-down behavior.
8. Verify rollback and recovery after Agent disconnects, command expiry, reboot, and failed updates before production use.

## API surface

The current API includes authenticated endpoints for summary, metrics/history, settings, nodes, enrollment, events, tunnel drafts, tunnel pairing, explicit GRE routes, licensing, Saanei panel connection CRUD/test, inbound and client lifecycle operations, subscription-link retrieval, and Agent command polling/acknowledgement. Consult `internal/api/server.go` for the authoritative route registration.

## Safety rules

- A saved draft or a merely paired tunnel is never reported as active.
- A tunnel becomes active only after observed engine checks succeed.
- Never execute arbitrary shell text received from the panel.
- Never modify the system default route implicitly.
- Never overwrite or remove routes/rules that are not marked as Darkoob-owned.
- Keep secrets out of logs; persist only hashes or encrypted material where appropriate.
- A successful CI or dashboard deployment does not replace real two-node network acceptance tests.
