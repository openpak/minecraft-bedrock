# Minecraft Bedrock Services Protocol (`bedrockd`)

`bedrockd` implements the Minecraft Bedrock (`v1.26.71` / `0100D71004694000`) backend hosts discovered at boot from `client.discovery.minecraft-services.net`.

## Host Routing

| Upstream Host | Service | Key Endpoints |
|---|---|---|
| `client.discovery.minecraft-services.net` | Discovery | `GET /api/v1.0/discovery/MinecraftPE/builds/{ver}`, `GET /api/v2.0/discovery/blob/client` |
| `authorization.franchise.minecraft-services.net` | Auth & Multiplayer Cert Chain | `POST /api/v1.0/session/start`, `POST /api/v1.0/multiplayer/session/start`, `GET /api/v1.0/keys`, `GET /api/v1.0/config/private` |
| `signaling-*.franchise.minecraft-services.net`, `signals.minecraft.net` | NetherNet WebRTC Signaling | `GET /ws/v1.0/messaging/connect[/{networkId}]` (WebSocket upgrade), JSON-RPC 2.0 `TurnConfig` / `NetherNetMessage` + legacy flat relay |
| `secondary.multiplayer.minecraft-services.net`, `sessiondirectory.minecraft-services.net` | Parties & Invites | `POST /api/v1.0/party/create`, `POST /api/v1.0/party/{id}/destination/p2p`, `POST /api/v1.0/party/{id}/invite`, `POST /api/v1.0/party/{id}/leave` |
| `messaging.mktpl.minecraft-services.net` | Screenshot Gallery & Messaging | `GET/POST /api/v1.0/gallery`, `GET/DELETE /api/v1.0/gallery/{id}`, `POST /api/v1.0/gallery/{id}/featured` |
| `entitlements.mktpl.minecraft-services.net`, `persona.mktpl.minecraft-services.net`, `marketplace.minecraft-services.net`, `store.mktpl.minecraft-services.net`, `cdn.gatherings.franchise.minecraft-services.net` | Dressing Room & OpenPak Rewards Cosmetics | `GET /api/v1.0/currencies/virtual/balances`, `GET /api/v1.0/player/inventory`, `POST /api/v1.0/transaction/virtual`, `GET /api/persona/items`, `GET /api/v1.0/layout/*`, `GET /public/openpak/{asset}` |
| `frontend.realms.minecraft-services.net`, `pocket.realms.minecraft.net`, `stories.realms.minecraft-services.net` | Realms Frontend & Stories | `GET /mco/client/compatible`, `GET /worlds`, `GET /worlds/{id}/join/pc`, `GET/POST /stories` |
| `gatherings*.franchise.minecraft-services.net` | Gatherings & Featured Community Servers | `GET /api/v1.0/gatherings`, `GET /api/v2.0/experiences`, `POST /api/v2.0/join/experience` |
| `safety.franchise.minecraft-services.net`, `chat.franchise.minecraft-services.net`, `telemetry.franchise.minecraft-services.net` | Safety, Chat & Telemetry | Profanity/chat policy endpoints, client telemetry ingest |

## Authentication & Multiplayer Certificate Chain

1. Client calls `POST /api/v1.0/session/start` with `{"user":{"token":"<PlayFab EntityToken | XBL3.0>","tokenType":"PlayFab"}}`.
2. `bedrockd` verifies the token against `playfabd` (`POST /internal/v1/entity/verify`) or `xbld` (`/internal/v1/verify`) and mints an HMAC-signed `MCToken <token>` valid for 24h.
3. Client calls `POST /api/v1.0/multiplayer/session/start` with its ephemeral ECDSA P-384 `publicKey` (DER SPKI base64).
4. `bedrockd` returns a 2-link ES384 JWT certificate chain (`root -> identity`) signed by the persistent ECDSA P-384 root key in `BEDROCK_DATA_DIR/root-p384.pem` plus a `signedToken` containing `extraData` (`displayName`, `identity` UUID, `XUID`, `titleId`).

## NetherNet WebRTC Signaling

- Accepts RFC 6455 WebSocket connections on `/ws/v1.0/messaging/connect` (or `/ws/v1.0/messaging/connect/{networkId}`).
- Immediately pushes a `TurnConfig` JSON-RPC 2.0 notification containing STUN URIs and coturn HMAC-SHA1 time-limited TURN credentials (`TURN_SECRET`).
- Relays JSON-RPC 2.0 `NetherNetMessage` frames (and legacy flat `From`/`To`/`Message` envelopes) between connected peers by `networkId` or `XUID`.
- Tracks active peer-to-peer world sessions and emits OpenPak Rewards events once two or more distinct accounts remain linked for `REWARDS_SESSION_MIN` (default 5 minutes):
  - `game_sessions.minecraft` (every eligible player)
  - `minecraft_worlds_hosted` (world host)
  - `minecraft_4p_sessions` (every eligible player when `>= 4` distinct accounts are in the same world)

## OpenPak Rewards Integration

- **Gameplay metrics emitted:**
  - `game_sessions.minecraft` (NetherNet Signaling + NPLN)
  - `minecraft_worlds_hosted` (NetherNet Signaling)
  - `minecraft_4p_sessions` (NetherNet Signaling)
  - `minecraft_gallery_uploads` (Screenshot Gallery)
  - `minecraft_featured_server_joins` (Gatherings / Realms join)
- **Original OpenPak Cosmetics (`game_id="minecraft"`):**
  - `openpak-cape-founder` (`persona_capes`, 50 pts)
  - `openpak-cape-aurora` (`persona_capes`, 75 pts)
  - `openpak-cape-obsidian` (`persona_capes`, 100 pts)
  - `openpak-cape-emerald` (`persona_capes`, 100 pts)
  - `openpak-cape-champion` (`persona_capes`, 200 pts)
  - `openpak-skinpack-explorers` (`skin_pack`, 150 pts — 4 original 64x64 Explorer skins bundled as a Bedrock skin pack ZIP)

## Storage & Privacy

PostgreSQL tables (`gallery_items`, `realm_stories`, `realms_worlds`) store only opaque `account_id` references — no gamertags, display names, or emails are stored in SQL.
`DELETE /internal/accounts/{id}/data` on the internal health/erasure listener (`:23591`) deletes all gallery uploads (DB rows + image blobs on disk) and Realm story posts for the account.
