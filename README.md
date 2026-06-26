# VPN Hub

Small central hub for Billy's VPN fleet.

The goal is deliberately boring infrastructure:

- one lightweight server process on the relay host
- SQLite storage, no Postgres dependency
- React dashboard served as static files
- cross-platform agent binaries for macOS, Windows, and Linux
- device heartbeats and config bootstrap
- no panel that rewrites Xray/sing-box behind our back

## Shape

```text
cmd/hub-server   Go API + static dashboard + SQLite
cmd/hub-agent    Go desktop agent: detect sing-box, bootstrap configs, heartbeat
web/             React dashboard
scripts/         build and deploy helpers
deploy/          systemd unit and production env template
configs/         example profile inventory
docs/            architecture/security notes
```

## Current MVP

Server:

- `POST /api/enroll`
- `POST /api/enroll/claim`
- `POST /api/device/heartbeat`
- `GET /api/device/config`
- `POST /api/node/enroll`
- `POST /api/node/heartbeat`
- `GET /api/public/downloads/manifest`
- `GET /api/admin/stats`
- `GET /api/admin/devices`
- `GET /api/admin/nodes`
- `GET /api/admin/invites`
- `POST /api/admin/invites`
- `GET /api/admin/events`
- `GET /api/admin/live` as SSE

Agent:

- finds `sing-box` on macOS, Windows, Linux
- checks common config locations and Windows `wintun.dll`
- gathers process/service health and coarse interface counters
- enrolls with the hub when no local device token exists
- sends periodic heartbeats
- does not start, stop, or mutate an existing VPN process

Public desktop binaries are published without embedded enrollment secrets. New desktop devices should be attached with short-lived invite codes from the dashboard instead of the global `HUB_ENROLL_TOKEN`.

Next layers are captured in [docs/ROADMAP.md](docs/ROADMAP.md): signed bootstrap bundles, server-side Xray/Hysteria/AWG collectors, route-graph profiles, and confidence-aware live telemetry.

## Local dev

```bash
cd /Users/billy/repos/vpn-hub
go mod tidy
pnpm -C web install
pnpm -C web approve-builds --all
pnpm -C web build

export HUB_DEV=1
export HUB_ADMIN_TOKEN=dev-admin
export HUB_ENROLL_TOKEN=dev-enroll
export HUB_DOWNLOAD_DIR=$PWD/data/downloads
go run ./cmd/hub-server
```

Open `http://127.0.0.1:47880` and use `dev-admin`.

Run one agent heartbeat:

```bash
export VPN_HUB_URL=http://127.0.0.1:47880
export VPN_HUB_ENROLL_TOKEN=dev-enroll
export VPN_HUB_AGENT_CONFIG=$PWD/data/dev-agent.json
go run ./cmd/hub-agent --once
```

Create an invite and claim it with the local agent:

```bash
CODE=$(curl -fsS -X POST http://127.0.0.1:47880/api/admin/invites \
  -H "Authorization: Bearer dev-admin" \
  -H "Content-Type: application/json" \
  -d '{"label":"local dev","platform":"darwin","profile":"default","max_uses":1,"expires_in_minutes":60}' | jq -r .code)

VPN_HUB_URL=http://127.0.0.1:47880 \
VPN_HUB_INVITE_CODE="$CODE" \
VPN_HUB_AGENT_CONFIG=$PWD/data/dev-agent-invite.json \
go run ./cmd/hub-agent --once
```

## Production stance

Do not expose the admin dashboard casually. The safest first deployment is:

- server listens on `127.0.0.1:47880`
- admin opens it through SSH tunnel:
  `ssh -L 47880:127.0.0.1:47880 root@176.57.218.240`
- device API is exposed later on a separate pinned-TLS listener, or via the same high port after TLS is configured
- agents support `VPN_HUB_TLS_PIN_SHA256` for self-signed IP certificates without trusting the certificate globally

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and [docs/SECURITY.md](docs/SECURITY.md).
Server rollout notes: [docs/ROLLOUT.md](docs/ROLLOUT.md).
