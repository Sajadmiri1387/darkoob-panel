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

- Partner allowance buckets are implemented: admins can grant a GB quota, a user-count quota, or both. Client creation reserves both limits atomically in PostgreSQL; failed panel creation releases the reservation. A zero quota means unlimited. GB usage here means provisioned client quota, not measured network traffic.
- Add a distinct **فروش تانل** area with one-time activation codes, code redemption, customer activation receipts, expiry/usage tracking and revocation.
- Add end-to-end Cloudflare DNS update tests with mocked record-list, create and patch responses.
- Build protocol-aware inbound templates and a node-side TCP/TLS/Reality health probe before any inbound can be recommended as “best”.
- Run live acceptance against a real Cloudflare zone, real Saanei versions/forks, and two enrolled nodes before production rollout.

## Tunnel sales activation codes

Open **فروش تانل** to issue a one-time code against a verified enabled inbound on a connected Saanei panel. The product records its volume, validity period, device limit and optional flow. Codes are stored as SHA-256 hashes, expire after seven days, and are shown only once to the operator.

Give the customer the code and the activation page URL `/#/redeem`. The customer enters the code and their name; Darkoob atomically reserves the code, creates the Saanei client, and returns subscription links if the panel version supports them. A redeemed code cannot be reused. Failed panel activations are marked failed so the operator can issue a replacement.

The redemption endpoint is public by design, but only accepts high-entropy one-time codes. The customer should receive the code through a private channel. Live rate-limiting and abuse monitoring remain a production-hardening item.

## Automatic public IP discovery

Agent v0.11.0 checks its outbound public IP at startup and every five minutes using fixed HTTPS IP-echo providers. Only globally routable addresses are accepted. The address is reported in the authenticated Agent heartbeat; the API verifies that the heartbeat credential belongs to that node before updating its saved address. If the address changes, Darkoob schedules synchronization of the Cloudflare DNS records bound to that node. Agents older than v0.11.0 continue to work, but do not report an observed public IP.

## Partner client lifecycle and quota reconciliation

New clients provisioned by a partner are recorded in the partner client allocation ledger with the customer label, panel, inbound and allocated GB. A partner can list only their own allocations, change a client's GB quota, extend expiry by 30 days, or delete the client. Increasing quota reserves the difference before the panel update; reducing quota or deleting the client releases the corresponding GB and user slot after the panel confirms the operation. Partner update/delete endpoints reject clients that are not in that partner's allocation ledger.
