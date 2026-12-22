# Architecture

## Control plane
The control plane owns users, node enrollment, desired tunnel state, policy, audit events, and UI/API access. It must not execute arbitrary shell commands from the browser.

## Node agent
The agent maintains an outbound control connection, reports heartbeat and capabilities, and applies signed, versioned jobs through a narrow privileged executor. Production enrollment must use short-lived one-time tokens and mTLS identities.

## Engine adapters
Each tunnel engine implements a common lifecycle contract:
- Validate configuration
- Plan changes without applying them
- Apply desired state
- Report observed state
- Health-check and roll back to last known-good state

The initial foundation does not install or configure tunnel interfaces.

## Reliability
Failover must validate a candidate path before switching routes and retain a timed rollback guard to prevent remote lockout.
