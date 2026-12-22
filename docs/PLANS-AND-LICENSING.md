# Standard and Premium plans

Mahdieh Panel uses one installer and one codebase. Every installation starts in **Standard** mode; a signed Premium license upgrades that same installation without reinstalling it.

## Current API milestone

- `GET /api/v1/plan` returns the installation ID, current tier, license status, expiry, and feature identifiers.
- `POST /api/v1/license/activate` accepts a signed Premium license and requires the existing admin Bearer token.
- The API verifies an Ed25519 signature using `LICENSE_PUBLIC_KEY`. The corresponding private signing key must stay only in the license issuer service and must never be shipped with the panel.
- The license is bound to the installation UUID created by the PostgreSQL migration.
- Expired or invalid licenses fall back to Standard entitlements. A license cannot be activated on a different installation.

## License wire format

The value sent as `license` is:

```text
base64url(payload-json).base64url(ed25519-signature)
```

The signature is Ed25519 over the exact UTF-8 bytes of the decoded JSON payload. Example payload shape:

```json
{
  "license_id": "lic_example",
  "installation_id": "UUID_FROM_GET_PLAN",
  "tier": "premium",
  "expires_at": 1790000000,
  "features": [
    "dashboard",
    "nodes.read",
    "nodes.enroll.basic",
    "tunnels.basic",
    "tunnels.wireguard",
    "tunnels.gre",
    "tunnels.frp",
    "tunnels.backhaul",
    "ports.advanced",
    "routing.multipath",
    "routing.failover",
    "monitoring.advanced",
    "cluster.load-balancing"
  ]
}
```

Set `LICENSE_PUBLIC_KEY` to the Base64-encoded 32-byte Ed25519 public key. The private key is not part of this repository. A license issuer and a secure key-management process still need to be built before production sales or issuing real licenses.

## Planned product policy

| Capability | Standard | Premium |
|---|---|---|
| Dashboard and basic node inventory | Included | Included |
| Basic tunnel management | Included | Included |
| WireGuard and GRE automation | Locked | Included |
| FRP and Backhaul automation | Locked | Included |
| Advanced port forwarding | Locked | Included |
| Multipath routing and automatic failover | Locked | Included |
| Advanced monitoring and cluster load balancing | Locked | Included |

Feature checks must be enforced by the API before a premium operation runs. Hiding or disabling a dashboard control alone is not an access-control boundary.

## Remaining work

This commit adds the plan model and signed-license activation API foundation. It does **not** yet provide a customer-facing license issuer, account login/session authentication, dashboard activation form, offline grace-period policy, or actual tunnel engines. The current admin Bearer token is a development credential and must not be exposed in browser code. Build the proper owner login/session layer before wiring license activation into the UI.
