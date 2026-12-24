# Per-inbound policy routing — implementation contract

## Status

Partial implementation in progress. Agent 0.14.0 fwmark route apply/remove/failover primitives with three-success primary failback hysteresis, pure Xray config mutation helpers, per-inbound policy schema/API, Saanei UI controls, staged Agent-first activation, Xray template update/restart/runtime verification, rollback, Xray-first removal, and scheduled per-inbound GRE health checks now exist on the feature branch. Saving a policy remains draft-only. An explicit Apply action first installs the isolated Agent route; after acknowledgement a background reconciler updates and verifies Xray. If Xray activation fails, Darkoob restores the original template before queuing Agent route cleanup; if rollback cannot be verified, it retains the route and marks the policy degraded. Active GRE deletion removes Xray objects and verifies runtime state before queuing Agent cleanup; the fwmark is released only after Agent acknowledgement. The current legacy GRE route manager remains destination-CIDR/host-level routing.

## Required operator experience

For each Saanei inbound, an administrator must be able to select one egress policy:

- Direct (use the node's normal routing)
- A selected active GRE tunnel
- A selected active backup/failover group

The selection belongs to the inbound, not to a destination CIDR shared by every service on the host. Different inbounds on the same Saanei node must be able to use different egress paths concurrently.

## Required packet path

1. Saanei/Xray must classify traffic by the inbound tag (or another stable, panel-supported inbound identity).
2. The matching Xray routing rule must send that traffic to a dedicated outbound tag.
3. That outbound must set a dedicated Linux socket mark (fwmark).
4. The Iran-side Agent must install an `ip rule fwmark` rule and a dedicated routing table for that mark, with the selected GRE peer/interface as next hop.
5. The Agent must persist only non-secret desired state and restore it safely after restart.
6. Failover must switch only the route table associated with that inbound's mark. It must not rewrite the main table or other inbound policies.

## Isolation and ownership rules

- Every managed inbound policy receives a stable, Darkoob-owned mark and routing-table identifier from a reserved, documented range.
- A mark/table cannot be reused while an active, applying, removing, or degraded policy references it.
- The Agent must inspect existing rules/routes before every mutation and refuse to take over resources it cannot prove are Darkoob-owned.
- Rule priorities and route protocol markers must be namespaced separately from the existing destination-CIDR route manager.
- No `0.0.0.0/0` route may be installed in the main table. A default route inside a dedicated fwmark table is allowed only after the matching mark rule and egress interface are verified and rollback is available.
- Management traffic, Agent heartbeats, panel API traffic, SSH, and unrelated host processes must remain on the normal main-table path.
- Removal is two-phase: disable/remove the Xray routing binding first, then remove the Agent fwmark rule and table after acknowledgement. If either side fails, retain a visible degraded record and do not silently free the mark.

## Saanei/Xray compatibility gate

Before enabling this feature for a panel, the integration must prove that the installed Saanei/3X-UI version supports all required operations:

- Read the current Xray routing configuration and outbound list.
- Add/update/remove a dedicated outbound with a controlled `sockopt.mark`.
- Add/update/remove an inbound-tag routing rule without deleting or reordering unrelated user rules.
- Apply/reload Xray configuration and verify the resulting runtime state.

If the panel API cannot safely perform these operations, the UI must show the feature as unsupported for that panel. It must not fall back to host-level destination routing while presenting it as per-inbound routing.

## API and data model acceptance criteria

A policy record must include at least:

- panel ID, inbound ID and stable inbound tag
- selected tunnel ID (and ordered backup tunnel IDs)
- fwmark and dedicated table ID
- desired state and observed state
- Xray apply status and Agent apply status
- last error, last verification time and timestamps

All create/update/delete operations must be idempotent and transactional at the control-plane level. The API must reject duplicate policies for the same panel/inbound pair and reject tunnel endpoints that do not originate from the panel's mapped Iran node.

## Failure and rollback matrix

| Failure | Required behavior |
| --- | --- |
| Xray rule/outbound update fails | Do not queue Agent route; preserve previous working policy |
| Agent rejects mark/table ownership | Roll back only the new Xray objects; preserve unrelated rules |
| Agent command expires | Mark policy degraded; retry or offer explicit rollback |
| GRE primary fails | Switch only this mark's table to first healthy configured backup |
| All GRE paths fail | Keep last known route, report unavailable; never silently send marked traffic through main |
| Agent restarts | Restore owned fwmark rules/tables from validated local state |
| Saanei panel restarts | Reconcile desired Xray objects and verify they still exist |
| Policy deletion partially fails | Keep allocation reserved until both Xray and Agent cleanup are confirmed |

## Required automated tests

- Validation and allocation tests for mark/table ranges and collisions.
- Agent tests for apply/remove idempotency, ownership checks, malformed payloads, and restart recovery.
- Tests proving two marks can route through two different GRE interfaces without changing the main table.
- Tests proving a failed primary selects only the configured backup for that mark.
- Saanei adapter tests with fixtures for every supported API version; unknown response formats must fail closed.
- API tests for duplicate inbound policies, cross-node tunnel rejection, partner authorization, and partial rollback.
- Integration test with a disposable Linux network namespace and mocked Saanei API before enabling production UI.

## Current implementation boundary

The existing `gre_route_apply` / `gre_route_remove` commands match destination CIDRs using one shared table and priority. They remain host-level routes. New `inbound_policy_route_apply` / `inbound_policy_route_remove` Agent commands can create a dedicated fwmark table, but the control plane does not yet allocate or orchestrate those policies. Pure Xray config helpers can add/remove a managed freedom outbound with `sockopt.mark` and a matching inbound-tag rule while preserving unrelated configuration, but they are not yet called by panel API handlers. The existing builder must continue to label host-level routes accurately until the full end-to-end acceptance contract passes.


## Current draft API implementation (2026-12-24)

- `GET /api/v1/saanei/panels/{id}/inbound-policies` lists saved policies and explicitly reports that execution is disabled.
- `PUT /api/v1/saanei/panels/{id}/inbounds/{inboundID}/policy` validates the live inbound and saves a Direct or GRE draft.
- `POST /api/v1/saanei/panels/{id}/inbounds/{inboundID}/policy/apply` activates a draft. Direct mode records the default route choice; GRE mode installs the isolated Agent route first and only then reconciles Xray.
- `DELETE /api/v1/saanei/panels/{id}/inbounds/{inboundID}/policy` deletes drafts/failed records directly, removes active Direct records directly, and performs Xray-first plus Agent-confirmed cleanup for active GRE policies.
- GRE drafts require the Saanei panel's mapped Iran node, Agent 0.12.0+, an active GRE tunnel with both endpoint Agents online, and a valid remote tunnel IPv4 address. Primary and up to three backup GRE tunnel IDs are stored in order.
- A per-node advisory lock protects fwmark allocation in the reserved 0xD000–0xD0FF range. Marks remain allocated while a draft, applying, active, removing, or degraded record exists.
- The Saanei UI exposes per-inbound Direct/GRE selection, primary/backup tunnel selection, save-draft, apply, lifecycle status, and safe deletion.
- The background reconciler retries interrupted Xray activation/removal work after process restarts. It also queues health checks for active GRE policies every 30 seconds; the Agent probes primary then backups in order and changes only that fwmark's route table. If all paths fail, it installs an unreachable default in that dedicated table to fail closed rather than allowing marked traffic to fall through to the main table. Expired route commands become degraded and retain their allocations; expired health checks are reported separately.

## Remaining activation gate

Do not treat this feature as production-ready yet. Remaining gates include a boot-time recovery hook that restores fail-closed policy rules before Xray starts, active policy drift reconciliation against Saanei and Agent state, failover hysteresis/anti-flap testing, Linux network-namespace integration tests, compatibility fixtures for supported Saanei versions, and live two-node acceptance. The periodic health worker can rebuild missing routes after the Agent reconnects, but it does not yet guarantee zero-window protection during boot. A separate five-minute Xray drift monitor now checks both the saved Saanei template and the running config; missing managed rules/outbounds are surfaced as `xray_status=drift`, while API/auth failures are reported separately as `check_failed`. Drift is detected, not silently overwritten. The current workflow is explicit-apply and automatic per-mark failover; no live production acceptance has been performed.
