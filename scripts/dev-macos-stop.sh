#!/usr/bin/env bash
set -Eeuo pipefail

UID_NUM="$(id -u)"
DOMAIN="gui/${UID_NUM}"

for label in dev.vpnhub.agent dev.vpnhub.web dev.vpnhub.server; do
  launchctl bootout "${DOMAIN}/${label}" >/dev/null 2>&1 || true
done

for label in dev.vpnhub.agent dev.vpnhub.web dev.vpnhub.server; do
  for _ in {1..30}; do
    launchctl print "${DOMAIN}/${label}" >/dev/null 2>&1 || break
    sleep 0.2
  done
done

echo "VPN Hub dev services stopped."
