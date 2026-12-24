# Tunnel engine status

## GRE over IPv4 — first executable adapter

The Linux Agent now supports a restricted GRE lifecycle:

1. The panel queues a typed `gre_apply` command for each paired endpoint.
2. Each Agent creates a deterministic `dkgreXXXXXXXX` interface using the public IPv4 pair.
3. Each side assigns its configured point-to-point /31 tunnel address and brings the interface up.
4. After both apply acknowledgements succeed, the panel queues `gre_verify` on both endpoints.
5. Each Agent runs a bounded ICMP probe through its GRE interface.
6. Only when both probes succeed does the panel mark the tunnel `active`.
7. If either apply or verification fails, the panel queues `gre_rollback` on both endpoints. Successful cleanup ends in `failed`; an unsuccessful cleanup is marked `degraded`.

The Agent accepts only these enumerated command types; it never executes shell text or arbitrary scripts. GRE requires Linux, IPv4 public addresses, `iproute2`, `iputils-ping`, and the Agent service capabilities `CAP_NET_ADMIN` and `CAP_NET_RAW`. The updated installer grants only those capabilities to the dedicated Agent service account. After publishing the Agent release from **Actions → Release Agent → Run workflow** with tag `v0.10.0`, update existing nodes with `sudo bash scripts/update-agent.sh` (or download and run the script from the repository). This updates the binary and service capabilities without re-enrolling the node or changing its stored credential.

**Network prerequisite:** allow IP protocol 47 (GRE) between the two public IPv4 addresses in both server firewalls and provider/security-group firewalls. Also allow ICMP echo requests/replies through the GRE interface for the initial peer verification. GRE does not use a TCP or UDP port. The configured tunnel addresses are point-to-point; this first adapter does not change the default route or install arbitrary routes.

An `active` GRE state means both interfaces are up and both peer probes passed at activation time. It does not imply that a default route or application traffic has been redirected.


## GRE route management — explicit destination networks

The first route manager applies selected IPv4 destination networks on the Iran-side Agent through the remote GRE peer. It uses a dedicated policy-routing table (42000), rule priority (42000), and route protocol marker (186). Existing rules at that priority and routes not marked as Darkoob-owned are never overwritten or removed.

- Only IPv4 CIDRs with prefix length /8 through /32 are accepted.
- The default route and very broad prefixes are rejected.
- Route changes are sent as typed `gre_route_apply` / `gre_route_remove` commands; no shell strings are accepted.
- The panel records `applying`, `active`, `removing`, `failed`, and `degraded` states from Agent acknowledgements.
- The Agent refuses to replace or delete a route in the dedicated table unless it is marked with protocol 186.
- The dashboard refreshes route state every 15 seconds and shows the latest primary/backup reachability results and probe time. Probe outcomes are persisted by the API. The route manager does not alter the system default route. A route may have up to five GRE backup tunnels in explicit priority order. Every 30 seconds the Iran-side Agent probes the primary and backup peers with bounded ICMP checks. If the primary is unreachable, it selects the first reachable backup in the configured order (for example Germany before Finland); when the primary responds again it automatically returns to primary. If no path responds, it preserves the last selected route and reports `both_down`. The Agent accepts the ordered `backup_paths` payload and retains compatibility with the earlier single-backup payload. Multi-backup route creation requires Agent v0.9.0 or newer. In the dashboard, the order in which backup checkboxes are selected is the failover priority; the route response and event log retain the selected tunnel IDs.

Routes are currently installed on the Iran-side node only, with the remote GRE tunnel address as next hop. The optional backup must be another active GRE tunnel originating from the same Iran-side node. The remote network must be reachable through the outside-side server's existing routing configuration.

## WireGuard over IPv4 — two-node encrypted tunnel

The Linux Agent v0.9.0 supports a two-endpoint WireGuard deployment lifecycle:

1. Both Agents generate independent private keys locally. The private key files are stored under the Agent data directory in `wireguard/`, mode 0600; only public keys are returned to the control plane.
2. After both public keys are received, the control plane queues a typed apply command to each endpoint. Each Agent creates a `dkwgXXXXXXXX` interface, assigns its own IPv4 address, configures the peer public key and endpoint, and sets persistent keepalive to 25 seconds.
3. Both endpoints use the configured UDP listen port. The outside endpoint is addressed by its public IPv4 address and the same UDP port.
4. After both apply acknowledgements, each Agent initiates peer traffic and verifies a non-zero WireGuard latest-handshake timestamp. ICMP replies are not required for success.
5. The tunnel becomes `active` only after both Agents report a completed handshake. Any apply, prepare, verification, or command-expiry failure triggers typed rollback on both nodes. Rollback removes the interface, private key, and saved recovery state; incomplete rollback is marked `degraded`.
6. The Agent stores the non-secret peer configuration locally with mode 0600 and restores the interface after Agent/host restart. The private key remains in its separate mode-0600 file. If restoration fails, the Agent logs a recovery warning; the operator must inspect the node and tunnel state.

The pairing flow requires both nodes online, public IPv4 addresses, Agent v0.9.0 or newer, Linux, `iproute2`, `wireguard-tools`, and `CAP_NET_ADMIN`. The installer and updater install `wireguard-tools`. Open the selected UDP listen port on both server firewalls and provider/security-group firewalls in both directions. The configured peer Allowed IP is restricted to one IPv4 /32 within the local tunnel subnet; arbitrary routed networks and default-route takeover are not enabled by this adapter.

Private keys never leave their respective servers and are never written to the panel database or command payloads. The control plane stores only public keys inside the Agent command result records. This first WireGuard adapter does not configure LAN routes or change the default route.

## TCP Forward — paired TCP relay

The Linux Agent v0.10.0 supports a direct TCP proxy from the Iran node to a service port on the paired outside node:

1. The operator selects an inbound TCP listen port on the Iran node (1024–65535) and a destination service port on the outside node.
2. The single-use pairing code connects the outside node. The control plane takes the outside node's registered IPv4 address; the destination host is not accepted from the browser.
3. The panel queues a typed `tcp_forward_apply` command only for the Iran Agent. The Agent binds a TCP listener on `0.0.0.0:<listen_port>` and proxies each accepted stream to `<outside_public_ipv4>:<target_port>`.
4. The tunnel becomes `active` only after the Agent successfully binds and acknowledges the listener. If the command fails or expires, the panel records `failed`.
5. The Agent persists the non-secret forward configuration with mode 0600 and restores the listener after restart. A typed `tcp_forward_rollback` command closes the listener; successful acknowledgement finalizes tunnel deletion.

This adapter is a TCP stream proxy, not a network-layer VPN. It does not forward UDP, preserve the original client source IP, configure firewall rules, provide port ranges, or install routes. The Iran-side inbound TCP port must be allowed in the Iran host/provider firewall. The target service port on the outside node must accept connections from the Iran node. The listener deliberately uses unprivileged ports (1024 and above), so the Agent does not need an additional privileged-port capability. A successful listener bind does not guarantee that the outside target application is healthy; verify the target service separately.

The Agent uses only typed commands and fixed Go networking operations; no shell command or user-provided destination hostname is executed.

## Other adapters

| Engine | Planned role | Status |
| --- | --- | --- |
| WireGuard | Encrypted two-node IPv4 tunnel | Implemented in Agent v0.9.0; LAN routing and multi-hop are not included |
| FRP | Reverse TCP/UDP forwarding | Not implemented; disabled in UI and rejected by API |
| Backhaul | TCP/UDP relay transport | Not implemented; disabled in UI and rejected by API |
| TCP Forward | Iran-side TCP listener relaying to the paired outside node's public IPv4 and selected service port | Implemented in Agent v0.10.0; TCP only, no firewall automation or source-IP preservation |
| Xray | Proxy/inbound integration | Not implemented |
| SSH | Restricted diagnostics and maintenance | Not implemented |

Transport and overlay are separate concepts. The planner must model encapsulation, encryption, routing, and port-forwarding as distinct layers.
