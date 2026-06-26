# Rollout

## Current Server Inventory

From `~/Documents/billynotes/vpn/servers`:

| Node | Role | Suggested labels | Watch ports |
|---|---|---|---|
| `176.57.218.240` | `relay` | RU relay / prod shared | `31482:raw-relay-to-91.201`, `31481:vless-diagnostic`, `58460:socks5-to-nl`, `49517:mtproto`, `51820:legacy-wg` |
| `91.201.114.192` | `exit` | VDSina NL primary | `47843:xhttp-reality`, `36712:hy2`, `39574:awg2`, `38540:mieru` |
| `89.124.90.41` | `exit` | VDSina ded v2 | `47843:xhttp-pq`, `443:vision`, `58329:hy2`, `46120:awg2` |
| `89.124.118.236` | `exit` | rasulvpn | `48430:xhttp-pq`, `27793:hy2`, `30136:awg2` |
| `82.23.163.16` | `exit` | HOSTKEY NL / BillyNotes host | `38872:hy2` |

Read-only SSH probe from this Mac succeeded for all five on 2026-06-26.

## Local Dev

```bash
cd /Users/billy/repos/vpn-hub
scripts/dev-macos-start.sh
open http://127.0.0.1:5173
```

Admin token in dev: `dev-admin`.

## Build Binaries

```bash
cd /Users/billy/repos/vpn-hub
go build -trimpath -ldflags="-s -w" -o dist/vpn-hub-server-linux-amd64 ./cmd/hub-server
go build -trimpath -ldflags="-s -w" -o dist/agents/vpn-hub-node-agent-linux-amd64 ./cmd/hub-node-agent
scripts/build-agent.sh
```

Desktop agents:

- macOS: `dist/agents/vpn-hub-agent-darwin-arm64`
- Linux desktop: `dist/agents/vpn-hub-agent-linux-amd64`
- Windows: `dist/agents/vpn-hub-agent-windows-amd64.exe`

Server/node agent:

- Linux servers: `dist/agents/vpn-hub-node-agent-linux-amd64`

## Publish Public Desktop Downloads

Public desktop artifacts are built without the global enroll token and uploaded to the hub downloads directory:

```bash
cd /Users/billy/repos/vpn-hub
scripts/publish-downloads.sh
```

Manifest:

```text
https://176.57.218.240:47880/api/public/downloads/manifest
```

Direct URLs:

- `https://176.57.218.240:47880/downloads/vpn-hub-agent-darwin-arm64`
- `https://176.57.218.240:47880/downloads/vpn-hub-agent-darwin-amd64`
- `https://176.57.218.240:47880/downloads/vpn-hub-agent-linux-amd64`
- `https://176.57.218.240:47880/downloads/vpn-hub-agent-windows-amd64.exe`

Create a one-use invite in the UI: `Downloads -> Create Invite`. The invite code is shown once. Send the direct binary URL plus that invite code to the person/device.

## Install Desktop Agent

Old global-token flow still works for controlled installs, but new human rollout should use invites.

Use the prod hub URL and cert pin when installing manually:

```bash
HUB_URL=https://176.57.218.240:47880
ENROLL_TOKEN=$(ssh root@176.57.218.240 "sudo sed -n 's/^HUB_ENROLL_TOKEN=//p' /etc/vpn-hub/hub.env")
TLS_PIN_SHA256=$(ssh root@176.57.218.240 "openssl x509 -in /etc/vpn-hub/tls.crt -outform DER | openssl dgst -sha256 -binary | xxd -p -c 256")
```

Linux desktop:

```bash
scp dist/agents/vpn-hub-agent-linux-amd64 root@HOST:/usr/local/bin/vpn-hub-agent
scp deploy/vpn-hub-agent.service root@HOST:/etc/systemd/system/vpn-hub-agent.service
ssh root@HOST "mkdir -p /etc/vpn-hub && cat >/etc/vpn-hub/agent.env <<EOF
VPN_HUB_URL=$HUB_URL
VPN_HUB_ENROLL_TOKEN=$ENROLL_TOKEN
VPN_HUB_TLS_PIN_SHA256=$TLS_PIN_SHA256
EOF
chmod 600 /etc/vpn-hub/agent.env
systemctl daemon-reload
systemctl enable --now vpn-hub-agent"
```

macOS one-shot smoke:

```bash
VPN_HUB_URL=$HUB_URL \
VPN_HUB_INVITE_CODE=REPLACE_WITH_INVITE_CODE \
VPN_HUB_TLS_PIN_SHA256=$TLS_PIN_SHA256 \
VPN_HUB_AGENT_CONFIG="$PWD/data/prod-mac-agent.json" \
dist/agents/vpn-hub-agent-darwin-arm64 --once
```

Windows one-shot smoke from PowerShell, run as Administrator:

```powershell
$env:VPN_HUB_URL="https://176.57.218.240:47880"
$env:VPN_HUB_INVITE_CODE="<invite-code>"
$env:VPN_HUB_TLS_PIN_SHA256="<cert-pin>"
.\vpn-hub-agent-windows-amd64.exe --once
```

## Install Node Agent On A VPN Server

Automated remote install:

```bash
HUB_URL=https://HUB_HOST_OR_IP:47880 \
ENROLL_TOKEN=REPLACE_WITH_ENROLL_TOKEN \
scripts/install-node-agent-remote.sh \
  root@176.57.218.240 ru-relay-176 relay RU nareshka 176.57.218.240 \
  '31482:raw-relay-to-91.201,31481:vless-diagnostic,58460:socks5-to-nl,49517:mtproto,51820:legacy-wg'
```

Manual version:

Copy binary and unit:

```bash
SERVER=root@176.57.218.240
scp dist/agents/vpn-hub-node-agent-linux-amd64 "$SERVER:/usr/local/bin/vpn-hub-node-agent"
scp deploy/vpn-hub-node-agent.service "$SERVER:/etc/systemd/system/vpn-hub-node-agent.service"
```

Create `/etc/vpn-hub/node-agent.env` on the server:

```bash
mkdir -p /etc/vpn-hub
cat >/etc/vpn-hub/node-agent.env <<'EOF'
VPN_HUB_URL=https://HUB_HOST_OR_IP:47880
VPN_HUB_NODE_ENROLL_TOKEN=REPLACE_WITH_ENROLL_TOKEN
VPN_HUB_NODE_CONFIG=/etc/vpn-hub/node-agent.json
VPN_HUB_NODE_NAME=ru-relay-176
VPN_HUB_NODE_ROLE=relay
VPN_HUB_NODE_REGION=RU
VPN_HUB_NODE_PROVIDER=nareshka
VPN_HUB_NODE_PUBLIC_IP=176.57.218.240
VPN_HUB_NODE_WATCH_PORTS=31482:raw-relay-to-91.201,31481:vless-diagnostic,58460:socks5-to-nl,49517:mtproto,51820:legacy-wg
EOF
chmod 600 /etc/vpn-hub/node-agent.env
```

Start:

```bash
systemctl daemon-reload
systemctl enable --now vpn-hub-node-agent
journalctl -u vpn-hub-node-agent -f
```

## Important Network Note

For multiple VPN servers to report into the hub, the hub API must be reachable from those servers.

Safe options:

1. Put the hub behind TLS on a high port, keep admin token strong, and pass `VPN_HUB_TLS_PIN_SHA256` to agents.
2. Use an SSH/Tailscale/private tunnel between servers.
3. Keep admin UI private, but expose only agent endpoints later through a tiny reverse proxy.

Do not send enrollment/device/node tokens over plain public HTTP.

## Current Production Hub

First safe deployment target:

- Hub host: `176.57.218.240`
- Local-only admin/API: `127.0.0.1:47880`
- Admin tunnel from this Mac:

```bash
ssh -N -L 47881:127.0.0.1:47880 root@176.57.218.240
open http://127.0.0.1:47881
```

Read tokens on the server:

```bash
ssh root@176.57.218.240 "sudo sed -n 's/^HUB_ADMIN_TOKEN=//p' /etc/vpn-hub/hub.env"
ssh root@176.57.218.240 "sudo sed -n 's/^HUB_ENROLL_TOKEN=//p' /etc/vpn-hub/hub.env"
```

For cross-server reporting without a domain, enable direct TLS on `176.57.218.240:47880`, compute the cert pin, then install remote node agents with:

```bash
HUB_URL=https://176.57.218.240:47880 \
ENROLL_TOKEN=REPLACE_WITH_ENROLL_TOKEN \
TLS_PIN_SHA256=REPLACE_WITH_CERT_SHA256 \
scripts/install-node-agent-remote.sh \
  root@91.201.114.192 nl-vdsina-91 exit NL vdsina 91.201.114.192 \
  '47843:xhttp-reality,36712:hy2,39574:awg2,38540:mieru'
```
