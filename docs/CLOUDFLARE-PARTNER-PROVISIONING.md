# Cloudflare DNS and partner provisioning

## Cloudflare connection

Open **Cloudflare DNS** from the main navigation. Create a Cloudflare API token scoped to the required zone with:
- Zone / Zone / Read
- Zone / DNS / Edit

Copy the zone ID from the Cloudflare zone overview. Add a connection name, zone ID, fully-qualified DNS record name, record type (A or AAAA), proxy setting and token. Darkoob validates the token against the Cloudflare zone API and verifies that the DNS name belongs to that zone.

Tokens are encrypted at rest using the installation encryption key and are never returned to the browser. Back up `/etc/darkoob-panel/panel.env`; losing the encryption key makes stored Cloudflare tokens and Saanei credentials unrecoverable.

To synchronize DNS, select a node and click **همگام‌سازی IP**. Darkoob reads that node's registered public address, checks that it matches the configured A/AAAA type, then updates the existing matching DNS record or creates it if absent. The operation is scoped to the saved zone, record name and type. It does not modify nameservers, SSL/TLS mode, firewall rules or unrelated DNS records.

The Cloudflare proxy toggle is saved per connection. For protocols that are not supported by Cloudflare's HTTP proxy, use DNS-only mode; enabling the orange-cloud proxy does not make arbitrary TCP/UDP services proxy-compatible.

## Partner client provisioning

The partner workspace now includes **صدور کانفیگ مشتری**. It lists only Saanei panels assigned to that partner and enabled inbounds from the selected panel. The partner enters a customer label, quota in GB, expiry in days, device limit and optional flow. Darkoob creates the Saanei client through the existing authenticated panel adapter and requests its subscription links when the connected panel version supports that API.

The generated client identifier is currently derived from a normalized customer label plus a unique suffix. The customer label itself is not yet a separate persisted CRM-to-client relation. A panel that does not expose the subscription-link API may create the client successfully but will not return a share link in Darkoob.

## Remaining release work

- Partner allowance buckets are implemented: admins can grant a GB quota, a user-count quota, or both. Client creation reserves both limits atomically in PostgreSQL; failed panel creation releases the reservation. A zero quota means unlimited. GB usage here means provisioned client quota, not measured network traffic.
- Add a distinct **فروش تانل** area with one-time activation codes, code redemption, customer activation receipts, expiry/usage tracking and revocation.
- Add Cloudflare DNS test/update integration tests with mocked API responses.
- Add automated inbound recommendation: measure reachability/latency/handshake and only label an inbound “best” when the health criteria and protocol-specific checks pass. Never create an inbound solely from a domain/IP guess.
- Run live acceptance against a real Cloudflare zone, real Saanei versions/forks, and two enrolled nodes before production rollout.
