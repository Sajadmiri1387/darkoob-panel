# Saanei / 3X-UI integration

## Add a panel

1. Open **پنل سنایی** in Darkoob Panel.
2. Enter a display name and the panel base URL. Include the scheme, host, port, and any reverse-proxy base path, but do not append `/login` or an API route.
3. Enter a panel username and password.
4. Save. Darkoob tests the session login and inbound-list API before persisting the connection.

Use HTTPS with a valid certificate. HTTP sends the login credentials over an unencrypted connection. If the panel is behind a reverse proxy, the supplied base URL must preserve its configured path prefix.

## Authentication and credential storage

- Darkoob uses a cookie-backed panel session. For current 3X-UI releases it first obtains the session-bound token from `GET /csrf-token` and sends it as `X-CSRF-Token` on login. Older releases without this endpoint use the legacy login flow.
- The panel password or API token is encrypted with AES-256-GCM before it is stored in PostgreSQL. The 32-byte key is provided through `PANEL_ENCRYPTION_KEY` in `/etc/darkoob-panel/panel.env`.
- Password mode uses the session cookie and CSRF flow. For a panel with TOTP two-factor authentication enabled, create an API token in Settings → Security → API Token and select **توکن API** in Darkoob. Darkoob sends it as `Authorization: Bearer ...` for panel API calls; it does not need to store or repeatedly request a one-time authenticator code.
- Treat the API token like a full administrator credential. Keep it private and revoke it in the Saanei panel when the Darkoob connection is removed or no longer needed.
- Fresh installations generate the key automatically. The panel updater adds one to older installations if it is missing, without replacing an existing key.
- Keep a secure backup of `/etc/darkoob-panel/panel.env`. Losing the key makes previously stored panel credentials unrecoverable; affected connections must be removed and added again.
- The browser never receives the saved password or encrypted credential bytes. Inbound responses are projected to safe metadata and client identifiers; client UUIDs, passwords, flows, stream settings and private keys are removed.

## Current feature scope

- Add, test, edit, and remove multiple independent panel connections.
- View live inbound metadata and safe client metadata without exposing UUIDs, passwords, flows, private keys, or stream settings in list responses.
- Create, edit (advanced JSON), enable, disable, and delete inbounds. Full inbound configuration is returned only to owner/admin/operator roles with Cache-Control: no-store.
- Create clients with generated protocol credentials, update expiry/quota/device limits, enable/disable, renew, delete, view/reset per-client traffic, and retrieve share/subscription links.
- A Saanei panel can be assigned to only one partner at a time, preventing cross-partner client visibility. Partners can manage clients on their exclusively assigned panels; inbound configuration writes remain owner/admin/operator-only.
- Connection status and last successful check are stored per panel.

Authentication supports both username/password sessions and encrypted Bearer API tokens (including panels where TOTP 2FA is enabled). Client mutations use the current 3X-UI Clients API endpoints (/panel/api/clients/add, /update/{email}, /del/{email}, and /links/{email}). Inbound mutations use /panel/api/inbounds/add, /update/{id}, /setEnable/{id}, and /del/{id}. For older 2.x-style panels, Darkoob falls back to the legacy inbound-scoped add/update/delete and traffic/reset endpoints when the modern client endpoint returns HTTP 404 or 405. The adapter does not assume every custom fork follows either contract; test unusual forks before production use. 2FA login and detailed cross-panel usage aggregation are not implemented yet.
