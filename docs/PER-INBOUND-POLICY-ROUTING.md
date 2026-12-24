# Per-inbound policy routing — current implementation status

## Product behavior

Each Saanei inbound can have an independent egress policy:
- **Direct**: use the node's normal routing.
- **GRE**: use one selected active GRE tunnel and up to three ordered backups.

Policies are saved as drafts first. Live activation is guarded by the server-side feature flag `DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED`, which is disabled by default. The Saanei UI reads this state and disables Apply while the flag is off.

## Implemented on this branch

### Control plane and Saanei
- Policy schema/API supports list, save draft, apply, and delete.
- The API validates the live Saanei inbound ID and stable Xray inbound tag.
- GRE policies require the Saanei panel to be mapped to the Iran node, both GRE endpoint Agents to be online, and tunnel interfaces/peer addresses to validate.
- The policy allocator reserves a unique fwmark in `0xD000–0xD0FF` per node. A mark remains allocated while its policy is retained.
- Activation is Agent-first: install the isolated fwmark route and wait for Agent acknowledgement, then update the Saanei Xray template, restart Xray, and verify the running config.
- If Xray activation fails, Darkoob attempts to restore the previous template before queuing Agent route cleanup. If rollback cannot be verified, the route and mark remain reserved and the policy is marked degraded.
- Removal is Xray-first. The mark is released only after the Agent confirms route and local-state cleanup.
- The UI displays lifecycle, route health, Xray drift, Agent-offline uncertainty, active backup, and primary failback progress.
- Editing an active, applying, removing, or degraded policy is blocked until safe cleanup. A failed or draft record can be edited.

### Agent routing and failover
- Agent version is **0.14.0**.
- Each mark has its own Linux routing table and deterministic rule priority. The main table is never changed.
- Every route in a managed table is checked for the Darkoob route ownership marker `proto 186`; foreign routes/rules are not overwritten.
- Health checks run every 30 seconds. The Agent probes the primary and ordered backups and changes only that mark's table.
- If all GRE paths fail, an `unreachable default` is installed in that dedicated table. If the route switch fails, the Agent attempts to install the same fail-closed guard.
- Anti-flap failback keeps a healthy backup active until the primary passes **three consecutive successful probes**. A failed health observation resets the recovery streak.
- Stale Agent heartbeats are surfaced as `agent_offline`; the UI does not report an unverified route as healthy.

### Boot recovery and local state
- The Agent persists non-secret policy state atomically at `/var/lib/darkoob-agent/inbound-policy-state.json` with restrictive file permissions.
- The Agent restores fail-closed guards on normal startup before it begins polling commands.
- The installer and Agent updater require Agent **0.14.0 or newer** and install `darkoob-policy-guard.service`. It restores the unreachable defaults and fwmark rules before `network-pre.target`.
- The installer also adds `Requires=` and `After=` dependencies to the common `x-ui.service`, `3x-ui.service`, and `xray.service` units, and scans systemd service `ExecStart` definitions for custom units that launch the `xray` binary directly.
- A custom wrapper unit that starts Xray indirectly (rather than launching the binary in `ExecStart`) must be wired to `darkoob-policy-guard.service` with the same dependencies.

### Xray drift detection
- A five-minute monitor checks both the saved Saanei Xray template and the running Xray config.
- Missing managed outbound/routing objects are surfaced as `xray_status=drift`.
- Saanei API/auth/network failures are surfaced separately as `xray_status=check_failed`.
- Drift is detected and shown; it is not silently overwritten because doing so could overwrite administrator changes.

## Safety boundaries

- No default route is installed in the host main table.
- Each policy uses only its own fwmark table.
- Route-table cleanup only touches routes carrying Darkoob's `proto 186` marker.
- Xray objects are managed by exact tag/rule matching; unrelated settings are preserved.
- The live activation flag must remain unset or `false` until the acceptance gates below pass.

## Automated verification

Unit tests cover:
- fwmark validation, route ownership, and malformed payloads;
- Xray config preservation, idempotency, conflicts, removal, and runtime verification;
- ordered failover, three-success failback hysteresis, and the default-off execution flag;
- local Agent policy-state persistence and cleanup.

A Linux network-namespace integration test is included. On a privileged Linux host with `iproute2`, `iputils-ping`, root, and `CAP_NET_ADMIN`, it exercises:
- two independent marks and routing tables;
- boot-time fail-closed restoration;
- switching one mark to its backup without changing the other mark;
- all-paths-down fail-closed behavior; and
- cleanup of owned rules, routes, and local state.

Hosted CI may skip the privileged network-namespace runtime path if the runner lacks the required capabilities.

## Remaining production acceptance gates

1. Run the network-namespace integration test on a privileged Linux runner and retain its test output.
2. Verify systemd ordering on every supported Saanei distribution/version; add a drop-in for any custom Xray service name.
3. Run two-node acceptance with the actual Iran and foreign GRE endpoints, including restart/reboot, primary loss, backup loss, and recovery.
4. Verify the supported Saanei API response shapes and Xray runtime behavior on each supported panel version.
5. Keep `DARKOOB_INBOUND_POLICY_EXECUTION_ENABLED` unset or `false` until all gates pass.

No production deployment or live two-node acceptance has been performed from this branch. Keep PR #6 in Draft until those gates pass.
