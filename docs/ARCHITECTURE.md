# Architecture

## Verdict

Build this as a small hub, not as a VPN panel.

The hub should manage inventory, config distribution, and telemetry. It should not become the authority that rewrites live Xray/sing-box configs on every heartbeat. That matches the current relay setup, where the relay is intentionally simple and the live notes warn against putting a heavy panel on the prod box.

## Components

### Hub server

- Go HTTP server.
- SQLite in WAL mode.
- Static React dashboard served by the same binary.
- Admin API protected by `HUB_ADMIN_TOKEN`.
- Device API protected by per-device bearer tokens.
- Optional TLS by `HUB_TLS_CERT` and `HUB_TLS_KEY`.

SQLite is enough here. Expected scale is tens of devices, not millions of events. It avoids Postgres memory overhead on the existing 2 CPU / 4 GB relay host.

### Desktop agent

The agent is a statistics and bootstrap daemon.

It may:

- discover `sing-box`
- verify config presence
- write initial config only when missing
- send health and traffic heartbeats
- install itself as launchd/systemd/Windows service in a later milestone

It must not:

- stop/start the user's VPN without an explicit future command
- rewrite existing configs silently
- install random third-party VPN cores without an auditable bundle

### Mobile support

Stock iOS/Android cannot run our always-on daemon in the same way desktops can.

For mobile, the hub should initially serve:

- per-user/per-device subscription links
- QR/manual profiles
- server-side stats from Xray/Hysteria/AmneziaWG where available
- last-seen based on server counters, not local heartbeat

## Data model

- device: OS, hostname, owner, labels, active profile, config version
- core: `sing-box`, `xray`, `mihomo`, `amneziawg`, `external-client`
- server node: relay/exit/shared prod host
- endpoint: protocol daemon/listener on a server node
- profile: protocol bundle plus a route graph
- heartbeat: process health, config hash, traffic counters, checks
- metric sample: normalized rx/tx, state, source, confidence
- event: enrollment, config drift, stale device, server errors

Use explicit confidence labels in UI and API. Mixed VPN telemetry lies if the dashboard pretends every number is exact.

## Measurement strategy

Desktop precision levels:

1. Best: sing-box local API enabled in generated configs.
2. Good: TUN/Wintun/network interface counters.
3. Fallback: process running + config hash + external reachability probes.

Mobile precision levels:

1. Per-user Xray stats using unique email/UUID.
2. Hysteria server stats/logs if userpass is split per user.
3. AmneziaWG latest handshake and transfer per peer.
4. No local heartbeat unless using a custom mobile client.

The dashboard must show mobile as `server-inferred` unless a local companion/client app sends a real heartbeat.

## Deployment

First production deployment should be local-admin only:

```text
hub-server listens on 127.0.0.1:47880
admin UI is opened via SSH tunnel
device ingestion is enabled later on a pinned-TLS high port
```

This keeps the admin UI domain-independent without adding a new public attack surface.
