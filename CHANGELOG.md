# Changelog — minecraft-bedrock

## Unreleased

- Minecraft Legends (`1.18.19068`, Switch `01007C6012CC8000`, `openpak/prds#648`): advertise `playfabTitleId: "1401D"` in `internal/discovery` for `1.18.*` builds while keeping `"20CA2"` for Bedrock `1.20+`.
- Full Minecraft Bedrock Rewards catalog (`internal/cosmetics`, `tools/gen-rewards-catalog`, `openpak/prds#625`): expanded from 6 starter cosmetics to all 47 original OpenPak Bedrock items across all 7 dynamically deliverable content types (12 Capes, 6 Skin Packs / 24 skins, 12 Character Creator Persona pieces across 8 slots, 5 Custom Emotes, 5 Resource Packs `.mcpack`, 4 Playable World Templates `.mctemplate` with valid Bedrock NBT `level.dat`, 3 Behavior Add-Ons `.mcaddon`), added recurring UTC `MM-DD` seasonal availability gating (`SeasonStart`/`SeasonEnd`) so seasonal items only appear during their right season while owned items stay in inventory year-round, and added category-specific 128×128 preview art generation.
- Initial `bedrockd` service for Minecraft Bedrock Switch `v1.26.71` (`0100D71004694000`, `openpak/prds#625`): Discovery, Auth & ES384 Multiplayer JWT chain, NetherNet WebRTC Signaling + TURN, Parties & Invites, Screenshot Gallery, Realms frontend & Stories, Gatherings / Featured Community Servers, Safety/Chat/Telemetry, and OpenPak Rewards-backed Dressing Room (original OpenPak Capes & Explorers Skin Pack).
