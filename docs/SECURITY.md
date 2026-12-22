# Security baseline

- Use mTLS for agent-to-control-plane communication in production.
- Enrollment tokens must be single-use, short-lived, and stored hashed.
- Agents accept only typed jobs from a strict allowlist.
- Never expose an unrestricted shell API.
- Validate tunnel configuration before applying it.
- Use least privilege; isolate privileged network helpers.
- Record actor, target, request ID, result, and timestamp for mutations.
- Protect secrets at rest with an external key or OS-backed secret store.
- Pin release versions and verify checksums/signatures.
- Keep a rollback path for routing changes.

The current heartbeat token is a development placeholder and is not suitable for public production deployment.
