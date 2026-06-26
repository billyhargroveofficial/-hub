#!/usr/bin/env bash
set -Eeuo pipefail

usage() {
  cat <<'EOF'
Usage:
  HUB_URL=... ENROLL_TOKEN=... scripts/install-node-agent-remote.sh root@IP name role region provider public_ip 'port[:label],...'

Example:
  HUB_URL=https://176.57.218.240:47880 \
  ENROLL_TOKEN=... \
  scripts/install-node-agent-remote.sh \
    root@176.57.218.240 ru-relay-176 relay RU nareshka 176.57.218.240 \
    '31482:raw-relay-to-91.201,31481:vless-diagnostic,58460:socks5-to-nl,49517:mtproto,51820:legacy-wg'
EOF
}

if [ "$#" -ne 7 ]; then
  usage >&2
  exit 2
fi

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
SERVER="$1"
NODE_NAME="$2"
NODE_ROLE="$3"
NODE_REGION="$4"
NODE_PROVIDER="$5"
NODE_PUBLIC_IP="$6"
WATCH_PORTS="$7"
HUB_URL="${HUB_URL:-}"
ENROLL_TOKEN="${ENROLL_TOKEN:-}"
TLS_PIN_SHA256="${TLS_PIN_SHA256:-}"

if [ -z "${HUB_URL}" ] || [ -z "${ENROLL_TOKEN}" ]; then
  echo "HUB_URL and ENROLL_TOKEN are required." >&2
  usage >&2
  exit 2
fi

BIN="${ROOT_DIR}/dist/agents/vpn-hub-node-agent-linux-amd64"
if [ ! -x "${BIN}" ]; then
  mkdir -p "${ROOT_DIR}/dist/agents"
  GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "${BIN}" "${ROOT_DIR}/cmd/hub-node-agent"
fi

TMP_ENV="$(mktemp)"
cat >"${TMP_ENV}" <<EOF
VPN_HUB_URL=${HUB_URL}
VPN_HUB_NODE_ENROLL_TOKEN=${ENROLL_TOKEN}
VPN_HUB_NODE_CONFIG=/etc/vpn-hub/node-agent.json
VPN_HUB_NODE_NAME=${NODE_NAME}
VPN_HUB_NODE_ROLE=${NODE_ROLE}
VPN_HUB_NODE_REGION=${NODE_REGION}
VPN_HUB_NODE_PROVIDER=${NODE_PROVIDER}
VPN_HUB_NODE_PUBLIC_IP=${NODE_PUBLIC_IP}
VPN_HUB_NODE_WATCH_PORTS=${WATCH_PORTS}
VPN_HUB_TLS_PIN_SHA256=${TLS_PIN_SHA256}
EOF

scp "${BIN}" "${SERVER}:/tmp/vpn-hub-node-agent"
scp "${ROOT_DIR}/deploy/vpn-hub-node-agent.service" "${SERVER}:/tmp/vpn-hub-node-agent.service"
scp "${TMP_ENV}" "${SERVER}:/tmp/vpn-hub-node-agent.env"
rm -f "${TMP_ENV}"

ssh "${SERVER}" '
  set -Eeuo pipefail
  install -m 0755 /tmp/vpn-hub-node-agent /usr/local/bin/vpn-hub-node-agent
  mkdir -p /etc/vpn-hub
  install -m 0600 /tmp/vpn-hub-node-agent.env /etc/vpn-hub/node-agent.env
  install -m 0644 /tmp/vpn-hub-node-agent.service /etc/systemd/system/vpn-hub-node-agent.service
  systemctl daemon-reload
  systemctl enable --now vpn-hub-node-agent
  systemctl restart vpn-hub-node-agent
  systemctl --no-pager --full status vpn-hub-node-agent
'
