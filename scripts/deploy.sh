#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "${SCRIPT_DIR}/.." && pwd)"

SERVER="${SERVER:-root@176.57.218.240}"
REMOTE_USER="${REMOTE_USER:-vpnhub}"
SERVICE="${SERVICE:-vpn-hub}"
GOOS_TARGET="${GOOS_TARGET:-linux}"
GOARCH_TARGET="${GOARCH_TARGET:-amd64}"
HUB_ENV_FILE="${HUB_ENV_FILE:-deploy/hub.env}"

GREEN='\033[0;32m'
RED='\033[0;31m'
CYAN='\033[0;36m'
NC='\033[0m'

log() { echo -e "${GREEN}[+]${NC} $1"; }
err() { echo -e "${RED}[x]${NC} $1"; exit 1; }
trap 'err "Deploy failed at line ${LINENO}"' ERR

admin_scheme() {
  if grep -q '^HUB_TLS_CERT=' "${HUB_ENV_FILE}" && grep -q '^HUB_TLS_KEY=' "${HUB_ENV_FILE}"; then
    echo "https"
  else
    echo "http"
  fi
}

cd "${ROOT_DIR}"
echo -e "${CYAN}=== VPN Hub Deploy ===${NC}"

if [ ! -f "${HUB_ENV_FILE}" ]; then
  err "Missing ${HUB_ENV_FILE}. Copy deploy/hub.env.example and fill tokens."
fi

log "Building web UI..."
if command -v pnpm >/dev/null 2>&1; then
  pnpm -C web install --frozen-lockfile
  pnpm -C web approve-builds --all || true
  pnpm -C web build
else
  npm --prefix web install
  npm --prefix web run build
fi

log "Building server binary for ${GOOS_TARGET}/${GOARCH_TARGET}..."
mkdir -p dist
GOOS="${GOOS_TARGET}" GOARCH="${GOARCH_TARGET}" CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "dist/${SERVICE}" ./cmd/hub-server

log "Uploading binary and web assets..."
ssh "${SERVER}" "mkdir -p /tmp/${SERVICE}-deploy /var/lib/${SERVICE} /var/www/${SERVICE} /var/www/${SERVICE}-downloads /etc/${SERVICE}"
scp "dist/${SERVICE}" "${SERVER}:/tmp/${SERVICE}-deploy/${SERVICE}"
COPYFILE_DISABLE=1 tar -cf - -C web/dist . | ssh "${SERVER}" "rm -rf /var/www/${SERVICE:?}/* && tar -xf - -C /var/www/${SERVICE}"
scp "${HUB_ENV_FILE}" "${SERVER}:/etc/${SERVICE}/hub.env"
scp deploy/vpn-hub.service "${SERVER}:/etc/systemd/system/${SERVICE}.service"

log "Installing service..."
ssh "${SERVER}" "
  id -u ${REMOTE_USER} >/dev/null 2>&1 || useradd --system --home /var/lib/${SERVICE} --shell /usr/sbin/nologin ${REMOTE_USER}
  install -m 0755 /tmp/${SERVICE}-deploy/${SERVICE} /usr/local/bin/${SERVICE}
  chown -R ${REMOTE_USER}:${REMOTE_USER} /var/lib/${SERVICE} /var/www/${SERVICE} /var/www/${SERVICE}-downloads
  chown root:${REMOTE_USER} /etc/${SERVICE}/hub.env
  chmod 640 /etc/${SERVICE}/hub.env
  systemctl daemon-reload
  systemctl enable --now ${SERVICE}
  systemctl restart ${SERVICE}
  systemctl --no-pager --full status ${SERVICE}
"

log "Deploy complete. Admin tunnel: ssh -L 47881:127.0.0.1:47880 ${SERVER#*@}"
log "Open: $(admin_scheme)://127.0.0.1:47881"
