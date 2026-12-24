#!/usr/bin/env bash
set -euo pipefail

if [[ "$(id -u)" -ne 0 ]]; then echo "Run this updater as root (sudo)." >&2; exit 1; fi
command -v curl >/dev/null || { echo "curl is required" >&2; exit 1; }
command -v sha256sum >/dev/null || { echo "sha256sum is required" >&2; exit 1; }
command -v systemctl >/dev/null || { echo "systemd is required" >&2; exit 1; }
systemctl cat darkoob-agent.service >/dev/null 2>&1 || { echo "Darkoob Agent service is not installed." >&2; exit 1; }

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
minimum_tag="v0.8.0"
if [[ "$(printf '%s\\n' "$minimum_tag" "$release_tag" | sort -V | head -n1)" != "$minimum_tag" ]]; then
  echo "Agent release $release_tag is too old; Darkoob requires $minimum_tag or newer." >&2
  exit 1
fi
curl -fsSL "$base/SHA256SUMS" -o "$tmp/SHA256SUMS"
(cd "$tmp" && grep -F " $asset" SHA256SUMS | sha256sum --check --status) || { echo "Agent checksum verification failed" >&2; exit 1; }
install -o root -g root -m 0755 "$tmp/$asset" /usr/local/bin/darkoob-agent
install -d -o root -g root -m 0755 /etc/systemd/system/darkoob-agent.service.d
cat > /etc/systemd/system/darkoob-agent.service.d/10-network-capabilities.conf <<'UNIT'
[Service]
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW
UNIT
systemctl daemon-reload
systemctl restart darkoob-agent.service
sleep 2
systemctl is-active --quiet darkoob-agent.service || { systemctl --no-pager --full status darkoob-agent.service; exit 1; }
echo "Darkoob Agent updated and running. Check logs with: journalctl -u darkoob-agent -f"
