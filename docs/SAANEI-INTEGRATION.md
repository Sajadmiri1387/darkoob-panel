# Saanei / 3X-UI integration

## Add a panel

1. Open **پنل سنایی** in Darkoob Panel.
2. Enter a display name and the panel base URL. Include the scheme, host, port, and any reverse-proxy base path, but do not append `/login` or an API route.
3. Enter a panel username and password.
4. Save. Darkoob tests the session login and inbound-list API before persisting the connection.

Use HTTPS with a valid certificate. HTTP sends the login credentials over an unencrypted connection. If the panel is behind a reverse proxy, the supplied base URL must preserve its configured path prefix.

## Authentication and credential storage

- Darkoob uses a cookie-backed panel session. For current 3X-UI releases it first obtains the session-bound token from `GET /csrf-token` and sends it as `X-CSRF-Token` on login. Older releases without this endpoint use the legacy login flow.
- The panel password is encrypted with AES-256-GCM before it is stored in PostgreSQL. The 32-byte key is provided through `PANEL_ENCRYPTION_KEY` in `/etc/darkoob-panel/panel.env`.
- Fresh installations generate the key automatically. The panel updater adds one to older installations if it is missing, without replacing an existing key.
- Keep a secure backup of `/etc/darkoob-panel/panel.env`. Losing the key makes previously stored panel credentials unrecoverable; affected connections must be removed and added again.
- The browser never receives the saved password or encrypted credential bytes. Inbound responses are projected to safe metadata and client identifiers; client UUIDs, passwords, flows, stream settings and private keys are removed.

## Current feature scope

- Add, test, edit, and remove multiple independent panel connections.
- View inbound name, protocol, port, enable state, listen address, and client email/enable/comment/expiry/quota metadata.
- Connection status and last successful check are stored per panel.
- Inbound/client data is available to owner, admin, and operator roles. Viewer accounts can see connection metadata but cannot fetch inbound/client details.

The current adapter is read-only for inbound and client resources. Creating/editing/deleting inbounds, client CRUD/renewal, subscription-link management, detailed traffic history, and cross-panel usage aggregation are not yet implemented. Do not treat the read-only connection as a full replacement for the native 3X-UI interface.
