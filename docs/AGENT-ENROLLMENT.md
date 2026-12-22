# Agent enrollment

## Create a one-time enrollment token
The control-plane admin token is required. Tokens expire after 15 minutes and can be used once.

```bash
curl -X POST http://127.0.0.1:8080/api/v1/enrollment-tokens \
  -H "Authorization: Bearer $API_TOKEN"
```

The response contains the plaintext enrollment token. Copy it securely; only its SHA-256 hash is stored by the API.

## Enroll a node
Build the agent and run it with the enrollment token:

```bash
CONTROL_PLANE_URL=https://control.example.com \
ENROLLMENT_TOKEN='one-time-token-from-admin' \
NODE_ID='edge-iran-01' NODE_NAME='Iran Edge 01' \
./mahdieh-agent
```

The agent exchanges the one-time token for a per-node credential. The response credential is shown only once. Set `NODE_TOKEN` to that value on later restarts; the enrollment token is consumed and cannot be reused.

## Important security boundary
This milestone provides hashed, per-node bearer credentials over HTTPS. It is **not mTLS**. Use TLS at the reverse proxy and do not send enrollment tokens over plaintext HTTP. Mutual TLS, encrypted credential storage on the node, credential rotation/revocation endpoints, and a production installer remain future work.
