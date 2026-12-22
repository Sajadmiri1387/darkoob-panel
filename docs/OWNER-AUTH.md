# Owner login and Premium activation

## First owner account

Set these environment variables before the first API startup:

- `OWNER_EMAIL`: owner email address.
- `OWNER_PASSWORD`: a unique password with at least 14 characters.

On startup the API inserts the owner account if that email does not already exist. Passwords are stored as bcrypt hashes. Changing these variables later does not overwrite an existing account password.

## Login

- `POST /api/v1/auth/login` with JSON `{"email":"...","password":"..."}`.
- On success the API issues an HttpOnly, SameSite=Strict cookie named `mah_session` with a 12-hour lifetime.
- `GET /api/v1/auth/me` returns the current session user.
- `POST /api/v1/auth/logout` revokes the session and clears the cookie.
- Session tokens are random, and only SHA-256 hashes are stored in PostgreSQL.

Set `COOKIE_SECURE=true` when serving the panel over HTTPS. Keep it false only for local HTTP development. Use the same origin for the dashboard and API in production. Do not put `API_TOKEN`, owner passwords, or license private keys in browser code.

## Premium activation

After owner login, the dashboard sends the signed license to `POST /api/v1/license/activate`. The API accepts either an authenticated owner session or the development/admin Bearer token. The license must be signed by the Ed25519 private key held by the separate license issuer. Only the public key belongs on the panel server.

The current implementation is a first authentication milestone, not a finished commercial identity platform. Before production, add rate limiting / login throttling, password reset and rotation, multi-factor authentication, session management UI, owner recovery, audit logs, and a separate license issuer with revocation and renewal workflows.
