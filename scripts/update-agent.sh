#!/usr/bin/env bash
set -Eeuo pipefail

BIN="/usr/local/bin/darkoob-agent"
SERVICE="darkoob-agent.service"
TMP="$(mktemp -d)"
BACKUP="$TMP/darkoob-agent.previous"
REPLACED=0

cleanup(){ rm -rf "$TMP"; }
rollback(){
  local rc=$?
  if [[ "$REPLACED" -eq 1 && "$rc" -ne 0 ]]; then
    echo "[warning] New Agent did not start; restoring the previous binary." >&2
    if [[ -s "$BACKUP" ]]; then
      install -o root -g root -m 0755 "$BACKUP" "$BIN"
      systemctl restart "$SERVICE" || true
    else
      echo "[warning] No previous Agent binary backup was available." >&2
    fi
  fi
  cleanup
  exit "$rc"
}
trap rollback EXIT

if [[ "$(id -u)" -ne 0 ]]; then echo "Run this updater as root (sudo)." >&2; exit 1; fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v sha256sum >/dev/null || { echo "sha256sum is required" >&2; exit 1; }
command -v systemctl >/dev/null || { echo "systemd is required" >&2; exit 1; }
if ! command -v wg >/dev/null 2>&1; then
  command -v apt-get >/dev/null 2>&1 || { echo "wireguard-tools is missing; install it manually on this distribution." >&2; exit 1; }
  export DEBIAN_FRONTEND=noninteractive
  apt-get update
  apt-get install -y wireguard-tools
fi
systemctl cat "$SERVICE" >/dev/null 2>&1 || { echo "Darkoob Agent service is not installed." >&2; exit 1; }
[[ -x "$BIN" ]] || { echo "Installed Agent binary was not found." >&2; exit 1; }

arch="$(uname -m)"
case "$arch" in x86_64|amd64) asset="darkoob-agent-linux-amd64";; aarch64|arm64) asset="darkoob-agent-linux-arm64";; *) echo "Unsupported CPU architecture: $arch" >&2; exit 1;; esac
base="https://github.com/Sajadmiri1387/darkoob-panel/releases/latest/download"
effective_url="$(curl -fsSL -o "$TMP/$asset" -w '%{url_effective}' "$base/$asset")"
if [[ ! "$effective_url" =~ /releases/download/(v[0-9]+\.[0-9]+\.[0-9]+)/ ]]; then
  echo "Could not determine the Agent release version from GitHub." >&2
  exit 1
fi
release_tag="${BASH_REMATCH[1]}"
minimum_tag="v0.14.0"
if [[ "$(printf '%s\n' "$minimum_tag" "$release_tag" | sort -V | head -n1)" != "$minimum_tag" ]]; then
  echo "Agent release $release_tag is too old; Darkoob requires Agent $minimum_tag or newer for inbound policy boot recovery." >&2
  exit 1
fi
curl -fsSL "$base/SHA256SUMS" -o "$TMP/SHA256SUMS"
(cd "$TMP" && grep -F " $asset" SHA256SUMS | sha256sum --check --status) || { echo "Agent checksum verification failed" >&2; exit 1; }

cp -a "$BIN" "$BACKUP"
install -o root -g root -m 0755 "$TMP/$asset" "$BIN"
REPLACED=1
install -d -o root -g root -m 0755 /etc/systemd/system/darkoob-agent.service.d
cat > /etc/systemd/system/darkoob-agent.service.d/10-network-capabilities.conf <<'UNIT'
[Service]
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW
UNIT
if ! grep -q '^DARKOOB_AGENT_STATE_DIR=' /etc/darkoob-agent/agent.env; then
  echo 'DARKOOB_AGENT_STATE_DIR=/var/lib/darkoob-agent' >> /etc/darkoob-agent/agent.env
fi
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
systemctl restart "$SERVICE"
healthy=0
for _ in $(seq 1 15); do
  if systemctl is-active --quiet "$SERVICE"; then healthy=1; break; fi
  sleep 1
done
if [[ "$healthy" -ne 1 ]]; then
  systemctl --no-pager --full status "$SERVICE" >&2 || true
  journalctl -u "$SERVICE" --no-pager -n 40 >&2 || true
  echo "Agent health check failed." >&2
  exit 1
fi

REPLACED=0
echo "Darkoob Agent updated to $release_tag and is running."
echo "Logs: journalctl -u darkoob-agent -f"
