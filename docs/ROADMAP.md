# Roadmap

## Phase 1: Working Skeleton

- Go hub server with SQLite.
- React dashboard.
- Desktop agent enrollment and heartbeat.
- Safe read-only sing-box detection.
- SSH-tunnel admin access.
- Deploy script modeled after the existing production deploy flow, but isolated as its own service.

This is the current repo state.

## Phase 2: Real Bootstrap Bundles

- Add encrypted/signed config bundle storage.
- Add Ed25519 manifest signatures.
- Add first-run only config writing.
- Add platform installers:
  - Windows service + portable zip.
  - macOS LaunchAgent/pkg.
  - Linux systemd package.
- Add `sing-box check -c ... -D ...` validation before committing any new config.

Guardrail: if an existing config or running process is discovered, the agent reports drift/update status but does not overwrite it.

## Phase 3: Protocol Collectors

Add server-side adapters:

- Xray stats API per user/email.
- Hysteria2 Traffic Stats API.
- AmneziaWG `awg show ... dump`.
- raw relay socket/conntrack/interface counters.
- optional node metrics from `vnstat` or direct `/proc` reads.

Normalize all metrics with a confidence label:

- `agent_exact`
- `server_exact`
- `server_heuristic`
- `relay_count_only`
- `unknown`

## Phase 4: Profile Route Graph

Model profiles as graphs, not flat links:

```text
device -> relay endpoint -> exit endpoint -> internet
```

This is required for the current mobile relay path:

```text
Android -> 176.57.218.240:31482 raw TCP relay -> 91.201.114.192:47843 VLESS XHTTP REALITY
```

## Phase 5: Safer Admin UX

- Device matrix by person/device.
- Topology view per profile.
- Protocol health grouped by VLESS/Hy2/AWG/raw relay.
- Profile manager with QR/subscription export.
- Incidents page with sanitized errors.
- Role split: viewer/operator/admin.

## Deliberately Not In Scope

- Remote shell.
- Restart/fix buttons.
- Silent sing-box upgrades.
- Public unauthenticated admin UI.
- Generic VPN panel behavior that owns live Xray/sing-box configs.
