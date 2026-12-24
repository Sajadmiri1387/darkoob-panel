# Cloudflare DNS and partner provisioning

## Cloudflare connection

Open **Cloudflare DNS** from the main navigation. Create a Cloudflare API token scoped to the required zone with:
- Zone / Zone / Read
- Zone / DNS / Edit

Copy the zone ID from the Cloudflare zone overview. Add a connection name, zone ID, fully-qualified DNS record name, record type (A or AAAA), proxy setting and token. Darkoob validates the token against the Cloudflare zone API and verifies that the DNS name belongs to that zone.

Tokens are encrypted at rest using the installation encryption key and are never returned to the browser. Back up `/etc/darkoob-panel/panel.env`; losing the encryption key makes stored Cloudflare tokens and Saanei credentials unrecoverable.

To synchronize DNS initially, select a node and click **همگام‌سازی IP**. Darkoob reads that node's registered public address, checks that it matches the configured A/AAAA type, then updates the existing matching DNS record or creates it if absent. The connection is then bound to that node. When an operator later changes the node's public IP in Darkoob's server editor, Darkoob automatically re-syncs every Cloudflare record assigned to that node. The operation is scoped to the saved zone, record name and type. It does not modify nameservers, SSL/TLS mode, firewall rules or unrelated DNS records.

The Cloudflare proxy toggle is saved per connection. For protocols that are not supported by Cloudflare's HTTP proxy, use DNS-only mode; enabling the orange-cloud proxy does not make arbitrary TCP/UDP services proxy-compatible.

## Partner client provisioning

The partner workspace now includes **صدور کانفیگ مشتری**. It lists only Saanei panels assigned to that partner and enabled inbounds from the selected panel. The partner enters a customer label, quota in GB, expiry in days, device limit and optional flow. Darkoob creates the Saanei client through the existing authenticated panel adapter and requests its subscription links when the connected panel version supports that API.

The generated client identifier is currently derived from a normalized customer label plus a unique suffix. The customer label itself is not yet a separate persisted CRM-to-client relation. A panel that does not expose the subscription-link API may create the client successfully but will not return a share link in Darkoob.

## Remaining release work

- Add rate limiting and abuse monitoring for the public activation endpoint.
- Add Cloudflare DNS create/update integration tests with mocked provider responses.
- Add the tunnel-mode inbound builder and protocol-aware node-side reachability/latency checks. The current inbound studio creates VLESS + REALITY Direct; it does not yet claim the fastest or best route.
- Run live acceptance against a real Cloudflare zone, supported Saanei/3X-UI versions/forks, and two enrolled nodes before production rollout.

## Tunnel sales activation codes

Open **فروش تانل** to issue a one-time code against a verified enabled inbound on a connected Saanei panel. The product records its volume, validity period, device limit and optional flow. Codes are stored as SHA-256 hashes, expire after seven days, and are shown only once to the operator.

Give the customer the code and the activation page URL `/#/redeem`. The customer enters the code and their name; Darkoob atomically reserves the code, creates the Saanei client, and returns subscription links if the panel version supports them. A redeemed code cannot be reused. Failed panel activations are marked failed so the operator can issue a replacement.

The redemption endpoint is public by design, but only accepts high-entropy one-time codes. The customer should receive the code through a private channel. Live rate-limiting and abuse monitoring remain a production-hardening item.

## Automatic public IP discovery

Agent v0.11.0 checks its outbound public IP at startup and every five minutes using fixed HTTPS IP-echo providers. Only globally routable addresses are accepted. The address is reported in the authenticated Agent heartbeat; the API verifies that the heartbeat credential belongs to that node before updating its saved address. If the address changes, Darkoob schedules synchronization of the Cloudflare DNS records bound to that node. Agents older than v0.11.0 continue to work, but do not report an observed public IP.

## Partner client lifecycle and quota reconciliation

New clients provisioned by a partner are recorded in the partner client allocation ledger with the customer label, panel, inbound and allocated GB. A partner can list only their own allocations, change a client's GB quota, extend expiry by 30 days, or delete the client. Increasing quota reserves the difference before the panel update; reducing quota or deleting the client releases the corresponding GB and user slot after the panel confirms the operation. Partner update/delete endpoints reject clients that are not in that partner's allocation ledger.

## Direct inbound studio

The **سازنده هوشمند اینباند** page can ask a connected Saanei/3X-UI panel to scan its built-in REALITY target candidates. The panel performs live TLS feasibility checks and reports TLS 1.3, HTTP/2, X25519, certificate validity and latency; Darkoob ranks feasible candidates first and then by latency. Creating a VLESS + REALITY inbound performs a second live probe of the selected destination, checks for an enabled inbound already using the requested port, requests a fresh X25519 keypair from the panel, and creates the inbound with a random short ID. The private key remains on the Saanei server and only the public key and short ID are returned to Darkoob. This requires a 3X-UI version exposing the documented scanRealityTargets, scanRealityTarget and getNewX25519Cert APIs. Probe latency is measured from the panel server, not from every customer's network.


## GRE-routed Reality inbound builder

Saanei panel connections can now be associated with the Darkoob node hosting that panel. The inbound builder offers a GRE mode only when it finds an active GRE tunnel whose **local/Iran endpoint** matches the selected panel's mapped node. In that mode it creates the VLESS + REALITY inbound and requests a route for the operator-supplied IPv4 destination CIDR.

This is a **host-level route**, not an Xray inbound-specific routing policy: traffic from the server to that destination network uses GRE regardless of which inbound originated it. The builder says this explicitly and the API rejects broad/default routes (prefix shorter than /8), including `0.0.0.0/0`. Do not use this as a full-internet egress tunnel or assume per-customer isolation. Use explicit destination ranges and test reachability after the Agent applies the route.
