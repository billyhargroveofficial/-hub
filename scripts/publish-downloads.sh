#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
SERVER="${SERVER:-root@176.57.218.240}"
REMOTE_DIR="${REMOTE_DIR:-/var/www/vpn-hub-downloads}"
HUB_URL="${HUB_URL:-https://176.57.218.240:47880}"
TLS_PIN_SHA256="${TLS_PIN_SHA256:-}"

if [ -z "${TLS_PIN_SHA256}" ]; then
  TLS_PIN_SHA256="$(ssh "${SERVER}" "openssl x509 -in /etc/vpn-hub/tls.crt -outform DER | openssl dgst -sha256 -binary | xxd -p -c 256")"
fi

cd "${ROOT_DIR}"

echo "[+] Building public agent artifacts without enrollment secrets..."
HUB_URL="${HUB_URL}" ENROLL_TOKEN="" TLS_PIN_SHA256="${TLS_PIN_SHA256}" scripts/build-agent.sh

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

cp dist/agents/vpn-hub-agent-darwin-arm64 "${TMP_DIR}/vpn-hub-agent-darwin-arm64"
cp dist/agents/vpn-hub-agent-darwin-amd64 "${TMP_DIR}/vpn-hub-agent-darwin-amd64"
cp dist/agents/vpn-hub-agent-linux-amd64 "${TMP_DIR}/vpn-hub-agent-linux-amd64"
cp dist/agents/vpn-hub-agent-windows-amd64.exe "${TMP_DIR}/vpn-hub-agent-windows-amd64.exe"

sha256sum "${TMP_DIR}"/* >"${TMP_DIR}/SHA256SUMS" 2>/dev/null || shasum -a 256 "${TMP_DIR}"/* >"${TMP_DIR}/SHA256SUMS"

echo "[+] Publishing to ${SERVER}:${REMOTE_DIR}"
ssh "${SERVER}" "mkdir -p '${REMOTE_DIR}'"
scp "${TMP_DIR}"/* "${SERVER}:${REMOTE_DIR}/"
ssh "${SERVER}" "chown -R vpnhub:vpnhub '${REMOTE_DIR}' 2>/dev/null || true; chmod 0755 '${REMOTE_DIR}'; chmod 0644 '${REMOTE_DIR}'/*"

echo "[+] Public manifest:"
echo "    ${HUB_URL}/api/public/downloads/manifest"
