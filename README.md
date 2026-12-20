# Minecraft Bedrock Services (`openpak/minecraft-bedrock`)

OpenPak's Minecraft Bedrock backend (`bedrockd`), serving Switch Minecraft Bedrock (`0100D71004694000`, verified on `v1.26.71` / `v10878976`), Minecraft Legends (`01007C6012CC8000`, `v1.18.19068.0`), and cross-platform Bedrock clients across `*.minecraft-services.net` and `*.minecraft.net`.

| | |
| --- | --- |
| Networks | Nintendo Switch (plus cross-platform Bedrock clients) |
| Image | `ghcr.io/openpak/minecraft-bedrock:latest` |
| Ports | `23590/tcp` (HTTP/WS behind `nx-baas`/Traefik), `23591/tcp` (`GET /healthz`, `DELETE /internal/accounts/{id}/data`) |
| Licence | AGPL-3.0-only |

## What it serves

| Host family | Capabilities |
| --- | --- |
| `client.discovery.minecraft-services.net` | Endpoint discovery (`/api/v1.0/discovery/{clientType}/builds/{buildNumber}`, `/api/v2.0/discovery/blob/client`) advertising all OpenPak Bedrock endpoints, `playfabTitleId: "20CA2"` (Bedrock `1.20+`) or `"1401D"` (Minecraft Legends `1.18.*`), and OpenPak STUN/TURN |
| `authorization.franchise.minecraft-services.net` | `MCToken` session minting (`/api/v1.0/session/start`, `/refresh`, `/renew`), ES384 Bedrock multiplayer JWT certificate chain signing (`/api/v1.0/multiplayer/session/start`), linked accounts (`/api/v1.0/account/linked`) |
| `signaling-*.franchise.minecraft-services.net` | NetherNet WebRTC Signaling WebSocket (`WSS /ws/v1.0/messaging/connect` JSON-RPC 2.0 for Bedrock and `WSS /ws/v1.0/signaling/{networkId}` NetherNet v1 flat envelope for Minecraft Legends) with coturn HMAC-SHA1 TURN REST credentials (`TurnAuthServers`) and P2P session Rewards tracking |
| `secondary.multiplayer.minecraft-services.net` | Bedrock Parties & Game Invites (`/api/v1.0/party/*`, `/api/v1.0/game/invite`) |
| `entitlements.mktpl.*`, `persona-*.franchise.*`, `store.mktpl.*`, `cdn.*.minecraft-services.net` | OpenPak Rewards-backed Dressing Room, virtual currency balances (`/api/v1.0/currencies/virtual/balances`), owned inventory (`/api/v1.0/player/inventory`), virtual purchases (`/api/v1.0/transaction/virtual`), and CDN delivery of original OpenPak Capes & Explorers Skin Pack |
| `messaging.mktpl.minecraft-services.net` | Screenshot Gallery (`/api/v1.0/gallery/*`) with Postgres metadata + atomic disk storage + Rewards emission |
| `frontend.realms.*`, `bedrock.frontend*.realms.*`, `pocket.realms.minecraft.net`, `payments*.realms.*` | Realms compatibility (`/mco/client/compatible`), world listing/creation/joining, Realms Stories |
| `gatherings-*.franchise.minecraft-services.net` | Gatherings & Featured Community Servers (`/api/v2.0/dataquery/playercounts`, `/api/v2.0/join/*`) |
| `safety-*.franchise.*`, `chat.franchise.*`, `signals.minecraft.net` | Client safety metadata, text/skin scan, blocked-server check, chat signing, telemetry sink |

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `BEDROCK_ADDR` | `:23590` | HTTP/WebSocket listener |
| `BEDROCK_HEALTH_ADDR` | `:23591` | Internal `/healthz` and `DELETE /internal/accounts/{id}/data` |
| `BEDROCK_DATABASE_URL` | *(empty = in-memory)* | PostgreSQL DSN (schema `bedrock`) |
| `BEDROCK_STORAGE_DIR` | `./data` (`/app/data`) | Persistent ECDSA signing key + gallery blobs |
| `PLAYFAB_INTERNAL_URL` / `PLAYFAB_INTERNAL_KEY` | `http://127.0.0.1:22651` | `openpak/playfab` internal entity token verification |
| `XBL_INTERNAL_URL` / `XBL_INTERNAL_KEY` | `http://openpak-xbl:23513` | `openpak/xbl` internal XSTS verification |
| `VOICE_TURN_SECRET`, `VOICE_TURN_URLS`, `VOICE_STUN_URLS` | — | Coturn REST credentials for NetherNet WebRTC signaling |
| `REWARDS_EVENTS_URL`, `REWARDS_EVENTS_KEY[_FILE]` | — | OpenPak Rewards events & Dressing Room wallet |
| `BEDROCK_REALM_HOST`, `BEDROCK_REALM_PORT` | `""`, `19132` | Optional OpenPak Community Realm Bedrock server endpoint |
| `BEDROCK_FEATURED_SERVERS` | `""` | Optional comma-separated `id=Name@host:port` featured servers |
| `ACCOUNT_ERASE_KEY` | *(falls back to `NX_INTERNAL_KEY`)* | Bearer key for `DELETE /internal/accounts/{id}/data` |

## Build & test

```sh
GOWORK=off go vet ./... && GOWORK=off go test -race -count=1 ./...
```
