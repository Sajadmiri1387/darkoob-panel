# Darkoob Panel — Reference Capability Roadmap

This document maps publicly documented capabilities of the Hashem Panel reference project to an independent Darkoob implementation. It is an engineering plan, not a claim that the features are already implemented.

## Implementation boundary

The current upstream repository's LICENSE is a proprietary, reference-only notice. Darkoob must not copy its source, assets, branding, or implementation. This roadmap is based on publicly readable feature descriptions and protocol documentation. Darkoob keeps its own architecture, UI, naming, code, and security model.

## Current Darkoob foundation (verified in this repository)

- Dark Persian RTL dashboard, owner/admin/operator/viewer roles, session login, product-name setting.
- PostgreSQL-backed node inventory, one-time node enrollment, Linux Agent heartbeats and CPU/RAM/network counters.
- Tunnel records, Iran/outside pairing codes, and protocol configuration forms for WireGuard, GRE, FRP, Backhaul, and TCP Forward.
- Signed feature entitlements and a basic installer/release workflow.

**Important current limitation:** tunnel pairing only records the two endpoints. The Agent currently reports telemetry; it does not receive tunnel jobs or install/configure engines. A tunnel marked paired is not a live tunnel. Do not display it as active.

## Capability matrix

| Capability area | Target behavior in Darkoob | Current state | Priority |
| --- | --- | --- | --- |
| Setup and pairing | Role-aware Iran/foreign setup, secure expiring one-time bundle, automatic enrollment of multiple foreign peers | Basic two-node pairing exists; no remote provisioning | P0 |
| Node fleet | Central panel, lightweight node-only mode, secure node channel, remote node lifecycle, multi-hub topology | Inventory + heartbeat only | P0 |
| Tunnel engines | GRE+FRP, Backhaul (with/without GRE), Xray, SSH relay, spoof/advanced transports, IPv6 GRE, optional WireGuard | UI labels/config drafts only; no engine adapters | P0/P1 |
| GRE carriers | Direct GRE, WSS encapsulation, 6to4, 4in6; path checks before apply | Not implemented | P1 |
| Port forwarding | TCP/UDP mappings, ranges, target host/port, validation, firewall integration | TCP-forward draft only | P0 |
| Health model | Per-link state, latency, packet loss, jitter, traffic, stale detection, events | Node heartbeat/CPU/RAM/cumulative traffic | P0 |
| Safe changes | Two-sided apply, preflight, backup, health verification, timeout rollback, explicit observed status | Not implemented | P0 |
| Failover and Autopilot | Carrier selection, peer-coordinated switch, rollback guard, policy-based recovery | Not implemented | P1 |
| Cluster | Multiple foreign peers behind one Iran public port; failover, balance, sticky, least-latency, least-connections; multi-hub | Not implemented | P1 |
| Network tests | Transport/carrier matrix, latency/jitter/loss/MTU/throughput benchmark, route diagnosis | Not implemented | P1 |
| Operations | Watchdog, repair/doctor, logs, service restart, performance tuning/BBR, RAM-aware limits | Not implemented | P1 |
| Backup and updates | Encrypted backups, restore validation, stable/dev channels, SHA-256 verification, rollback on failed startup | Installer exists; no panel backup/update manager | P1 |
| Security | mTLS node identity/rotation, CSRF, login throttling, optional MFA, audit log, least-privilege terminal | Session roles and hashed tokens exist; hardening incomplete | P0/P1 |
| Web terminal | Explicitly disabled by default, short-lived authorization, audited restricted PTY | Not implemented | P2 |
| Customers | Day/traffic/speed plans, expiry enforcement, tunnel suspension and ledger | Not implemented | P2 |
| Notifications | Telegram/webhook alerts for state changes and operator actions | Event log only | P2 |
| CLI | Interactive darkoob command for status, logs, doctor, carrier, backup, update, node join | Not implemented | P2 |

## Delivery phases

### Phase 0 — Safety and truthful status (first)
1. Keep draft, awaiting_pair, and paired distinct from applying, active, degraded, failed, and rolling_back.
2. Introduce a versioned, typed node command protocol with per-node authorization, command expiry, idempotency keys, acknowledgements, and audit events.
3. Add a preflight/plan response before any network mutation.
4. Add integration tests for pairing expiry/replay, wrong-node authorization, duplicate jobs, and node disconnects.

### Phase 1 — A real first tunnel
1. Implement a minimal GRE adapter with strict input validation and explicit interface/address/route ownership.
2. Implement FRP TCP forwarding as a separate relay layer over the GRE link; keep GRE carrier and relay engine as separate concepts.
3. Apply on both endpoints through the node command channel.
4. Verify interface, route, relay process, and end-to-end health from both sides.
5. Roll back both endpoints if either side fails or the health deadline expires.
6. Only then mark the tunnel active.

### Phase 2 — Fleet and resilience
- Multi-node central management and node-only installation mode.
- Multiple foreign peers, multiple Iran hubs, topology view and cluster policies.
- Link probes, watchdog, coordinated carrier switch and rollback, then Autopilot behind an explicit entitlement.

### Phase 3 — More engines and diagnostics
- Backhaul with/without GRE; direct/WSS/6to4/4in6 GRE carriers.
- Xray and restricted SSH relay integrations.
- Path tests, benchmark, route/MTU diagnostics, port checks and scheduled history.
- IPv6-specific tunnel and forwarding support.

### Phase 4 — Operations and commercial features
- Encrypted backup/restore, signed update channels and automatic rollback.
- Telegram/webhook notifications, CLI, performance tuning.
- Customer plans, usage ledger, expiry enforcement, and optional audited web terminal.

## Non-negotiable implementation rules

- A saved configuration is never called an active tunnel.
- Never run arbitrary shell text received from the panel. Agents accept only a closed set of typed operations with validated arguments.
- Do not expose a root shell or unrestricted SSH credential in the web UI.
- Do not switch a live carrier without a two-sided rollback guard.
- Do not change the default route or firewall rules without an explicit plan and a recoverable rollback.
- Keep secrets out of logs and persist only hashes or encrypted material where appropriate.
- Every state shown in the UI must be backed by observed node/engine state, not inferred from a successful database write.

## Reference reading

The public reference material used to define this matrix includes its Persian overview, node architecture, engine selection, cluster, Autopilot, operations, customer, and API guides. The reference project's current license is proprietary/reference-only; no reference source code or assets are included in this roadmap.
