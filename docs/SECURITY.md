# Security Notes

## Threat model

This hub can eventually distribute VPN credentials. Treat it as sensitive infra, even if it starts as "just stats".

Primary risks:

- leaked enrollment token lets a stranger register a fake device
- leaked public desktop binary with an embedded enrollment token would let anyone enroll
- leaked device token lets a stranger fetch that device's config
- exposed admin UI leaks fleet status and possibly credentials
- config bundles in git leak VPN links
- unauthenticated high-port HTTP leaks tokens on hostile networks

## Rules

1. Keep real configs and share links out of git.
2. Use one-time or short-lived invites for human desktop rollout.
3. Store only hashes of device tokens.
4. Prefer SSH tunnel for admin UI.
5. Use TLS before exposing device API to the public internet.
6. Pin the hub certificate in agent builds if using a self-signed IP certificate.
7. Use per-person/per-device VPN credentials, not one shared UUID/password.
8. Keep the relay as a relay; do not let this hub mutate Xray/sing-box live configs automatically in v1.
9. Public download artifacts must not contain `HUB_ENROLL_TOKEN`.

## Recommended first public API setup

Admin:

```text
HUB_LISTEN=127.0.0.1:47880
ssh -L 47880:127.0.0.1:47880 root@176.57.218.240
```

Devices:

```text
HUB_LISTEN=0.0.0.0:47880
HUB_ALLOWED_REMOTE_ADDRS=91.201.114.192,89.124.90.41,89.124.118.236,82.23.163.16
HUB_TLS_CERT=/etc/vpn-hub/tls.crt
HUB_TLS_KEY=/etc/vpn-hub/tls.key
```

Then compute the leaf certificate pin and build agents with:

```bash
TLS_PIN_SHA256=$(openssl x509 -in /etc/vpn-hub/tls.crt -outform DER | openssl dgst -sha256 -binary | xxd -p -c 256)
HUB_URL=https://176.57.218.240:47880 \
ENROLL_TOKEN= \
TLS_PIN_SHA256=$TLS_PIN_SHA256 \
scripts/build-agent.sh
```

For systemd-installed node agents, put the same value in `VPN_HUB_TLS_PIN_SHA256`.

## Public Downloads And Invites

`GET /api/public/downloads/manifest` and `/downloads/*` are public on purpose. They are allowed through `HUB_ALLOWED_REMOTE_ADDRS` so a new computer can fetch an agent before it is trusted.

That is only acceptable because the published desktop binaries are built with:

```bash
ENROLL_TOKEN=""
```

Desktop enrollment should happen with:

```bash
VPN_HUB_INVITE_CODE=<one-time-code> ./vpn-hub-agent --once
```

The server stores invite code hashes, not raw codes. After claim, the agent writes its per-device token to the local config and clears `invite_code`.

Current limitations to harden next:

- sign the manifest and binaries
- replace SSE `?token=` with a cookie or admin-only websocket session
- add invite revoke endpoint and audit log details
- split admin and agent listeners when the hub grows past one trusted operator
