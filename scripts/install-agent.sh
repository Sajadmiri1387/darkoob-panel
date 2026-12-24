#!/usr/bin/env bash
set -euo pipefail

: "${CONTROL_PLANE_URL:?Set CONTROL_PLANE_URL to the HTTPS Darkoob API URL}"
: "${NODE_ID:?Set NODE_ID to a stable unique identifier}"
: "${NODE_NAME:?Set NODE_NAME to a readable server name}"
: "${ENROLLMENT_TOKEN:?Set the one-time enrollment token created in Darkoob Panel}"

case "$CONTROL_PLANE_URL" in https://*) ;; *) echo "CONTROL_PLANE_URL must use HTTPS" >&2; exit 1;; esac
if [[ ! "$NODE_ID" =~ ^[a-zA-Z0-9._-]{2,96}$ ]]; then echo "NODE_ID contains unsupported characters" >&2; exit 1; fi
if [[ "$NODE_NAME" == *$'\n'* || "$NODE_NAME" == *$'\r'* ]]; then echo "NODE_NAME must be a single line" >&2; exit 1; fi
if [[ "$(id -u)" -ne 0 ]]; then echo "Run this installer as root (sudo)." >&2; exit 1; fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v sha256sum >/dev/null || { echo "sha256sum is required" >&2; exit 1; }
if ! command -v ip >/dev/null 2>&1 || ! command -v ping >/dev/null 2>&1 || ! command -v wg >/dev/null 2>&1; then
  command -v apt-get >/dev/null 2>&1 || { echo "iproute2 and iputils-ping are required" >&2; exit 1; }
  export DEBIAN_FRONTEND=noninteractive
  apt-get update
  apt-get install -y iproute2 iputils-ping wireguard-tools
fi

arch="$(uname -m)"
case "$arch" in x86_64|amd64) asset="darkoob-agent-linux-amd64";; aarch64|arm64) asset="darkoob-agent-linux-arm64";; *) echo "Unsupported CPU architecture: $arch" >&2; exit 1;; esac
base="https://github.com/Sajadmiri1387/darkoob-panel/releases/latest/download"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
effective_url="$(curl -fsSL -o "$tmp/$asset" -w '%{url_effective}' "$base/$asset")"
if [[ ! "$effective_url" =~ /releases/download/(v[0-9]+\.[0-9]+\.[0-9]+)/ ]]; then
  echo "Could not determine the Agent release version from GitHub." >&2
  exit 1
fi
release_tag="${BASH_REMATCH[1]}"
minimum_tag="v0.14.0"
if [[ "$(printf '%s\\n' "$minimum_tag" "$release_tag" | sort -V | head -n1)" != "$minimum_tag" ]]; then
  echo "Agent release $release_tag is too old; Darkoob requires $minimum_tag or newer." >&2
  exit 1
fi
curl -fsSL "$base/SHA256SUMS" -o "$tmp/SHA256SUMS"
(cd "$tmp" && grep -F " $asset" SHA256SUMS | sha256sum --check --status) || { echo "Agent checksum verification failed" >&2; exit 1; }

id darkoob-agent >/dev/null 2>&1 || useradd --system --home-dir /var/lib/darkoob-agent --create-home --shell /usr/sbin/nologin darkoob-agent
install -d -o root -g root -m 0755 /usr/local/bin
install -o root -g root -m 0755 "$tmp/$asset" /usr/local/bin/darkoob-agent
install -d -o root -g darkoob-agent -m 0750 /etc/darkoob-agent
umask 077
cat > /etc/darkoob-agent/agent.env <<EOF
CONTROL_PLANE_URL=$CONTROL_PLANE_URL
NODE_ID=$NODE_ID
NODE_NAME=$NODE_NAME
ENROLLMENT_TOKEN=$ENROLLMENT_TOKEN
DARKOOB_TOKEN_FILE=/var/lib/darkoob-agent/node-token
DARKOOB_AGENT_STATE_DIR=/var/lib/darkoob-agent
EOF
chown root:darkoob-agent /etc/darkoob-agent/agent.env
chmod 0640 /etc/darkoob-agent/agent.env
install -d -o darkoob-agent -g darkoob-agent -m 0700 /var/lib/darkoob-agent

cat > /etc/systemd/system/darkoob-agent.service <<'UNIT'
[Unit]
Description=Darkoob Panel Node Agent
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=darkoob-agent
Group=darkoob-agent
EnvironmentFile=/etc/darkoob-agent/agent.env
ExecStart=/usr/local/bin/darkoob-agent
Restart=always
RestartSec=5
NoNewPrivileges=true
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/darkoob-agent
LockPersonality=true
MemoryDenyWriteExecute=true

[Install]
WantedBy=multi-user.target
UNIT

cat > /etc/systemd/system/darkoob-policy-guard.service <<'UNIT'
[Unit]
Description=Darkoob inbound policy fail-closed boot guard
DefaultDependencies=no
After=local-fs.target
Before=network-pre.target

[Service]
Type=oneshot
EnvironmentFile=-/etc/darkoob-agent/agent.env
ExecStart=/usr/local/bin/darkoob-agent --restore-inbound-policy-guards
RemainAfterExit=yes

[Install]
WantedBy=network-pre.target
UNIT

guard_xray_unit() {
  local unit="$1"
  systemctl cat "$unit" >/dev/null 2>&1 || return 0
  install -d -o root -g root -m 0755 "/etc/systemd/system/$unit.d"
  cat > "/etc/systemd/system/$unit.d/20-darkoob-policy-guard.conf" <<'UNIT'
[Unit]
Requires=darkoob-policy-guard.service
After=darkoob-policy-guard.service
UNIT
}

# Cover the common Saanei service names and custom units whose ExecStart
# launches the Xray binary directly.
for unit in x-ui.service 3x-ui.service xray.service; do
  guard_xray_unit "$unit"
done
while IFS= read -r unit; do
  exec_start="$(systemctl show --property=ExecStart --value "$unit" 2>/dev/null || true)"
  if [[ "$exec_start" =~ (^|[[:space:]/])xray([[:space:];}]|$) ]]; then
    guard_xray_unit "$unit"
  fi
done < <(systemctl list-unit-files --type=service --no-legend --no-pager | awk '$1 ~ /\.service$/ {print $1}')

systemctl daemon-reload
systemctl enable darkoob-policy-guard.service
systemctl start darkoob-policy-guard.service
systemctl enable --now darkoob-agent
# The Agent exchanges the one-time enrollment token for a persistent node credential.
# Remove the bootstrap secret from the root-owned EnvironmentFile once enrollment succeeds.
enrolled=0
for _ in $(seq 1 30); do
  if [[ -s /var/lib/darkoob-agent/node-token ]]; then
    enrolled=1
    break
  fi
  sleep 1
done
if [[ "$enrolled" -ne 1 ]]; then
  echo "[error] Agent enrollment did not complete within 30 seconds." >&2
  echo "The one-time enrollment token remains in /etc/darkoob-agent/agent.env so you can inspect connectivity and retry safely." >&2
  systemctl --no-pager --full status darkoob-agent.service >&2 || true
  journalctl -u darkoob-agent.service --no-pager -n 40 >&2 || true
  exit 1
fi
sed -i '/^ENROLLMENT_TOKEN=/d' /etc/darkoob-agent/agent.env
systemctl daemon-reload
systemctl restart darkoob-agent.service
sleep 2
systemctl is-active --quiet darkoob-agent.service || {
  echo "[error] Agent enrolled but did not remain active after removing the bootstrap token." >&2
  systemctl --no-pager --full status darkoob-agent.service >&2 || true
  exit 1
}
echo "Darkoob Agent installed and enrolled. Check: systemctl status darkoob-agent"
echo "Logs: journalctl -u darkoob-agent -f"
