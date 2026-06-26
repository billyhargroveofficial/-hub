#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

export VITE_HUB_PROXY_TARGET="${VITE_HUB_PROXY_TARGET:-https://176.57.218.240:47880}"
exec pnpm -C web dev --host 127.0.0.1 --port "${PORT:-5174}"
