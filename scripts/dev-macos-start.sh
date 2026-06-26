#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
UID_NUM="$(id -u)"
PNPM_BIN="${PNPM_BIN:-/opt/homebrew/bin/pnpm}"
DOMAIN="gui/${UID_NUM}"

bootout_label() {
  local label="$1"
  launchctl bootout "${DOMAIN}/${label}" >/dev/null 2>&1 || true
}

wait_service_gone() {
  local label="$1"
  local i
  for i in {1..30}; do
    if ! launchctl print "${DOMAIN}/${label}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.2
  done
  echo "Service still loaded after bootout: ${label}" >&2
  return 1
}

wait_port_free() {
  local port="$1"
  local i
  for i in {1..30}; do
    if ! lsof -nP -iTCP:"${port}" -sTCP:LISTEN >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.2
  done
  echo "TCP port still busy: ${port}" >&2
  lsof -nP -iTCP:"${port}" -sTCP:LISTEN >&2 || true
  return 1
}

bootstrap_plist() {
  local label="$1"
  local plist="$2"
  if ! launchctl bootstrap "${DOMAIN}" "${plist}"; then
    echo "Failed to bootstrap ${label}: ${plist}" >&2
    plutil -lint "${plist}" >&2 || true
    launchctl print "${DOMAIN}/${label}" >&2 || true
    echo "Relevant logs:" >&2
    tail -n 80 "${ROOT_DIR}/logs/hub-server.log" >&2 2>/dev/null || true
    tail -n 80 "${ROOT_DIR}/logs/web-dev.log" >&2 2>/dev/null || true
    tail -n 80 "${ROOT_DIR}/logs/hub-agent.log" >&2 2>/dev/null || true
    return 1
  fi
}

wait_http() {
  local url="$1"
  local i
  for i in {1..50}; do
    if curl -fsS "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.2
  done
  echo "HTTP endpoint did not become ready: ${url}" >&2
  return 1
}

mkdir -p "${ROOT_DIR}/data" "${ROOT_DIR}/logs"

GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${ROOT_DIR}/dist/vpn-hub-server-darwin-arm64" "${ROOT_DIR}/cmd/hub-server"

mkdir -p "${ROOT_DIR}/dist/agents"
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "${ROOT_DIR}/dist/agents/vpn-hub-agent-darwin-arm64" "${ROOT_DIR}/cmd/hub-agent"

cat > "${ROOT_DIR}/data/dev.vpnhub.server.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>dev.vpnhub.server</string>
  <key>ProgramArguments</key>
  <array>
    <string>${ROOT_DIR}/dist/vpn-hub-server-darwin-arm64</string>
  </array>
  <key>WorkingDirectory</key><string>${ROOT_DIR}</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>HUB_DEV</key><string>1</string>
    <key>HUB_ADMIN_TOKEN</key><string>dev-admin</string>
    <key>HUB_ENROLL_TOKEN</key><string>dev-enroll</string>
    <key>HUB_DATA_DIR</key><string>${ROOT_DIR}/data</string>
    <key>HUB_WEB_DIR</key><string>${ROOT_DIR}/web/dist</string>
    <key>HUB_DOWNLOAD_DIR</key><string>${ROOT_DIR}/data/downloads</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>${ROOT_DIR}/logs/hub-server.log</string>
  <key>StandardErrorPath</key><string>${ROOT_DIR}/logs/hub-server.log</string>
</dict>
</plist>
EOF

cat > "${ROOT_DIR}/data/dev.vpnhub.web.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>dev.vpnhub.web</string>
  <key>ProgramArguments</key>
  <array>
    <string>${PNPM_BIN}</string>
    <string>-C</string>
    <string>${ROOT_DIR}/web</string>
    <string>dev</string>
  </array>
  <key>WorkingDirectory</key><string>${ROOT_DIR}</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key><string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>${ROOT_DIR}/logs/web-dev.log</string>
  <key>StandardErrorPath</key><string>${ROOT_DIR}/logs/web-dev.log</string>
</dict>
</plist>
EOF

cat > "${ROOT_DIR}/data/dev.vpnhub.agent.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>dev.vpnhub.agent</string>
  <key>ProgramArguments</key>
  <array>
    <string>${ROOT_DIR}/dist/agents/vpn-hub-agent-darwin-arm64</string>
    <string>--interval</string>
    <string>10s</string>
  </array>
  <key>WorkingDirectory</key><string>${ROOT_DIR}</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>VPN_HUB_URL</key><string>http://127.0.0.1:47880</string>
    <key>VPN_HUB_ENROLL_TOKEN</key><string>dev-enroll</string>
    <key>VPN_HUB_AGENT_CONFIG</key><string>${ROOT_DIR}/data/mac-agent.json</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>${ROOT_DIR}/logs/hub-agent.log</string>
  <key>StandardErrorPath</key><string>${ROOT_DIR}/logs/hub-agent.log</string>
</dict>
</plist>
EOF

for label in dev.vpnhub.agent dev.vpnhub.web dev.vpnhub.server; do
  bootout_label "${label}"
done

wait_service_gone dev.vpnhub.agent
wait_service_gone dev.vpnhub.web
wait_service_gone dev.vpnhub.server
wait_port_free 5173
wait_port_free 47880

bootstrap_plist dev.vpnhub.server "${ROOT_DIR}/data/dev.vpnhub.server.plist"
wait_http "http://127.0.0.1:47880/healthz"
bootstrap_plist dev.vpnhub.web "${ROOT_DIR}/data/dev.vpnhub.web.plist"
wait_http "http://127.0.0.1:5173"
bootstrap_plist dev.vpnhub.agent "${ROOT_DIR}/data/dev.vpnhub.agent.plist"

echo "VPN Hub dev services started:"
echo "  backend: http://127.0.0.1:47880"
echo "  frontend: http://127.0.0.1:5173"
echo "  logs: ${ROOT_DIR}/logs"
