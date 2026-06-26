#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

HUB_URL="${HUB_URL:-http://127.0.0.1:47880}"
ENROLL_TOKEN="${ENROLL_TOKEN:-}"
TLS_PIN_SHA256="${TLS_PIN_SHA256:-}"
LDFLAGS="-s -w -X main.defaultHubURL=${HUB_URL} -X main.defaultEnrollToken=${ENROLL_TOKEN} -X main.defaultTLSPinSHA256=${TLS_PIN_SHA256}"

mkdir -p dist/agents

GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="${LDFLAGS}" -o dist/agents/vpn-hub-agent-darwin-arm64 ./cmd/hub-agent
GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="${LDFLAGS}" -o dist/agents/vpn-hub-agent-darwin-amd64 ./cmd/hub-agent
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="${LDFLAGS}" -o dist/agents/vpn-hub-agent-linux-amd64 ./cmd/hub-agent
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="${LDFLAGS}" -o dist/agents/vpn-hub-agent-windows-amd64.exe ./cmd/hub-agent
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="${LDFLAGS}" -o dist/agents/vpn-hub-node-agent-linux-amd64 ./cmd/hub-node-agent

echo "Built agents in dist/agents"
