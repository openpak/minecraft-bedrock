package cosmetics

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
)

// ExtraCatalog expands the starter set to the full 44-item OpenPak Minecraft
// Bedrock Rewards catalog covering every dynamically deliverable Bedrock asset
// type: Capes, Skin Packs, Character Creator Persona pieces (8 slots), Custom
// Emotes, Resource Packs (.mcpack), Playable World Templates (.mctemplate),
// and Behavior Add-Ons (.mcaddon).
var ExtraCatalog = []Item{
	// --- Additional Capes (5 new -> 10 total) ---
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000007",
		GameRef:     "openpak-cape-cherry",
		Slot:        "persona_capes",
		Name:        "Cherry Blossom Cape",
		Description: "Soft sakura petal weave bordered with warm cherrywood trim.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0xF2, 0x9C, 0xBB, 0xFF},
		Accent:      color.RGBA{0xFF, 0xE6, 0xF0, 0xFF},
		Trim:        color.RGBA{0x6E, 0x35, 0x45, 0xFF},
		AssetExt:    "png",
		SeasonStart: "03-01",
		SeasonEnd:   "05-31",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000008",
		GameRef:     "openpak-cape-deepdark",
		Slot:        "persona_capes",
		Name:        "Deep Dark Echo Cape",
		Description: "Dark sculk slate cloak lit with glowing cyan echo veins.",
		Price:       125,
		Rarity:      "epic",
		Primary:     color.RGBA{0x0A, 0x1A, 0x22, 0xFF},
		Accent:      color.RGBA{0x1E, 0xE6, 0xDF, 0xFF},
		Trim:        color.RGBA{0x0E, 0x4F, 0x57, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000009",
		GameRef:     "openpak-cape-netherite",
		Slot:        "persona_capes",
		Name:        "Netherite Forge Cape",
		Description: "Forged dark basalt mantle inlaid with molten ember runes.",
		Price:       150,
		Rarity:      "epic",
		Primary:     color.RGBA{0x2A, 0x24, 0x27, 0xFF},
		Accent:      color.RGBA{0xFF, 0x6A, 0x1A, 0xFF},
		Trim:        color.RGBA{0x5A, 0x43, 0x47, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000010",
		GameRef:     "openpak-cape-endstar",
		Slot:        "persona_capes",
		Name:        "End Starlight Cape",
		Description: "Void indigo starfield mantle with a luminous chorus crest.",
		Price:       175,
		Rarity:      "epic",
		Primary:     color.RGBA{0x12, 0x0C, 0x2E, 0xFF},
		Accent:      color.RGBA{0xE9, 0xD8, 0xFF, 0xFF},
		Trim:        color.RGBA{0x7C, 0x3A, 0xED, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000011",
		GameRef:     "openpak-cape-frost",
		Slot:        "persona_capes",
		Name:        "Winter Frost Cape",
		Description: "Glacier ice-blue mantle crowned with a crisp crystal emblem.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0x1D, 0x6E, 0xA8, 0xFF},
		Accent:      color.RGBA{0xE0, 0xF7, 0xFF, 0xFF},
		Trim:        color.RGBA{0x0D, 0x3B, 0x66, 0xFF},
		AssetExt:    "png",
		SeasonStart: "12-01",
		SeasonEnd:   "02-28",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000045",
		GameRef:     "openpak-cape-solstice",
		Slot:        "persona_capes",
		Name:        "Summer Solstice Cape",
		Description: "Sunlit coral-and-gold summer solstice mantle celebrating long Overworld days.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0xEA, 0x58, 0x0C, 0xFF},
		Accent:      color.RGBA{0xFD, 0xE0, 0x47, 0xFF},
		Trim:        color.RGBA{0x0E, 0xA5, 0xE9, 0xFF},
		AssetExt:    "png",
		SeasonStart: "06-01",
		SeasonEnd:   "08-31",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000046",
		GameRef:     "openpak-cape-autumn",
		Slot:        "persona_capes",
		Name:        "Harvest Maple Cape",
		Description: "Warm russet harvest cloak woven with a golden autumn maple crest.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0x9A, 0x34, 0x12, 0xFF},
		Accent:      color.RGBA{0xFB, 0xBF, 0x24, 0xFF},
		Trim:        color.RGBA{0x43, 0x14, 0x07, 0xFF},
		AssetExt:    "png",
		SeasonStart: "09-01",
		SeasonEnd:   "11-30",
	},

	// --- Additional Skin Packs (5 new -> 6 total, 24 skins) ---
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000012",
		GameRef:     "openpak-skinpack-builders",
		Slot:        "skin_pack",
		Name:        "OpenPak Master Builders Pack",
		Description: "Four original builder skins: Architect, Stone Mason, Timber Wright, and Blueprint Engineer.",
		Price:       125,
		Rarity:      "rare",
		Primary:     color.RGBA{0xC2, 0x7A, 0x2C, 0xFF},
		Accent:      color.RGBA{0xF5, 0xD7, 0x6E, 0xFF},
		Trim:        color.RGBA{0x4A, 0x32, 0x1D, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000013",
		GameRef:     "openpak-skinpack-nether",
		Slot:        "skin_pack",
		Name:        "Nether Raiders Skin Pack",
		Description: "Four Nether-forged explorer skins: Ember Knight, Basalt Scout, Quartz Alchemist, and Crimson Strider.",
		Price:       150,
		Rarity:      "epic",
		Primary:     color.RGBA{0x8F, 0x1D, 0x21, 0xFF},
		Accent:      color.RGBA{0xFF, 0x9F, 0x1C, 0xFF},
		Trim:        color.RGBA{0x2E, 0x14, 0x16, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000014",
		GameRef:     "openpak-skinpack-deepdark",
		Slot:        "skin_pack",
		Name:        "Deep Dark Divers Skin Pack",
		Description: "Four cavern explorer skins: Sculk Seeker, Lantern Delver, Amethyst Keeper, and Echo Ranger.",
		Price:       175,
		Rarity:      "epic",
		Primary:     color.RGBA{0x0D, 0x2B, 0x36, 0xFF},
		Accent:      color.RGBA{0x28, 0xE7, 0xDE, 0xFF},
		Trim:        color.RGBA{0x1D, 0x5E, 0x6B, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000015",
		GameRef:     "openpak-skinpack-cozy",
		Slot:        "skin_pack",
		Name:        "Cozy Crafters Skin Pack",
		Description: "Four peaceful village skins: Hearth Baker, Orchard Gardener, Meadow Beekeeper, and Pier Angler.",
		Price:       100,
		Rarity:      "common",
		Primary:     color.RGBA{0x4E, 0x8A, 0x52, 0xFF},
		Accent:      color.RGBA{0xF7, 0xDF, 0xA4, 0xFF},
		Trim:        color.RGBA{0x32, 0x54, 0x36, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000016",
		GameRef:     "openpak-skinpack-retro",
		Slot:        "skin_pack",
		Name:        "Retro Pixel Heroes Pack",
		Description: "Four arcade-inspired skins: 8-Bit Paladin, Synth Mage, Neon Ranger, and Starlight Pilot.",
		Price:       150,
		Rarity:      "epic",
		Primary:     color.RGBA{0x5B, 0x21, 0xB6, 0xFF},
		Accent:      color.RGBA{0x38, 0xBD, 0xF8, 0xFF},
		Trim:        color.RGBA{0xEC, 0x48, 0x99, 0xFF},
		AssetExt:    "zip",
	},

	// --- Character Creator Persona Pieces (12 items across 8 slots) ---
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000017",
		GameRef:     "openpak-head-crown",
		Slot:        "persona_head",
		Name:        "OpenPak Golden Crown",
		Description: "Gilded voxel crown set with teal and emerald gems for the Character Creator.",
		Price:       125,
		Rarity:      "epic",
		Primary:     color.RGBA{0xF5, 0xB8, 0x2E, 0xFF},
		Accent:      color.RGBA{0x2D, 0xD4, 0xBF, 0xFF},
		Trim:        color.RGBA{0x92, 0x5F, 0x0B, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000018",
		GameRef:     "openpak-head-explorer-hat",
		Slot:        "persona_head",
		Name:        "Explorer's Sun Hat",
		Description: "Wide-brimmed canvas expedition hat with a woven compass band.",
		Price:       60,
		Rarity:      "common",
		Primary:     color.RGBA{0xB8, 0x8B, 0x58, 0xFF},
		Accent:      color.RGBA{0x0F, 0x76, 0x6E, 0xFF},
		Trim:        color.RGBA{0x6E, 0x4B, 0x27, 0xFF},
		AssetExt:    "zip",
		SeasonStart: "06-01",
		SeasonEnd:   "08-31",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000019",
		GameRef:     "openpak-hood-aurora",
		Slot:        "persona_hood",
		Name:        "Aurora Voyager Hood",
		Description: "Deep-navy traveler's hood trimmed with shimmering northern-lights threading.",
		Price:       80,
		Rarity:      "rare",
		Primary:     color.RGBA{0x1B, 0x2A, 0x52, 0xFF},
		Accent:      color.RGBA{0x34, 0xD3, 0x99, 0xFF},
		Trim:        color.RGBA{0x8B, 0x5C, 0xF6, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000020",
		GameRef:     "openpak-face-redstone-goggles",
		Slot:        "persona_face_accessory",
		Name:        "Redstone Engineer Goggles",
		Description: "Brass tinkerer's goggles fitted with glowing redstone lenses.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0xA1, 0x62, 0x07, 0xFF},
		Accent:      color.RGBA{0xEF, 0x44, 0x44, 0xFF},
		Trim:        color.RGBA{0x45, 0x27, 0x0A, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000021",
		GameRef:     "openpak-face-night-visor",
		Slot:        "persona_face_accessory",
		Name:        "Cyan Echo Visor",
		Description: "Sleek dark-slate optical visor with luminous cyan deep-cavern telemetry glow.",
		Price:       90,
		Rarity:      "rare",
		Primary:     color.RGBA{0x1E, 0x29, 0x3B, 0xFF},
		Accent:      color.RGBA{0x22, 0xD3, 0xEE, 0xFF},
		Trim:        color.RGBA{0x0F, 0x17, 0x2A, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000022",
		GameRef:     "openpak-back-adventure-pack",
		Slot:        "persona_back",
		Name:        "Expedition Backpack",
		Description: "Sturdy leather-and-canvas backpack packed with rolled maps and a lantern.",
		Price:       100,
		Rarity:      "rare",
		Primary:     color.RGBA{0x7C, 0x4A, 0x24, 0xFF},
		Accent:      color.RGBA{0xFB, 0xBF, 0x24, 0xFF},
		Trim:        color.RGBA{0x3F, 0x24, 0x11, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000023",
		GameRef:     "openpak-back-crystal-wings",
		Slot:        "persona_back",
		Name:        "Amethyst Crystal Wings",
		Description: "Crystalline amethyst back wings that shimmer in faceted purple-cyan light.",
		Price:       175,
		Rarity:      "legendary",
		Primary:     color.RGBA{0x7E, 0x22, 0xCE, 0xFF},
		Accent:      color.RGBA{0xE8, 0x79, 0xF9, 0xFF},
		Trim:        color.RGBA{0x38, 0xBD, 0xF8, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000024",
		GameRef:     "openpak-top-harbor-jacket",
		Slot:        "persona_top",
		Name:        "OpenPak Harbor Jacket",
		Description: "Teal maritime windbreaker featuring the OpenPak golden compass crest.",
		Price:       65,
		Rarity:      "common",
		Primary:     color.RGBA{0x0D, 0x73, 0x77, 0xFF},
		Accent:      color.RGBA{0xF5, 0xC4, 0x3A, 0xFF},
		Trim:        color.RGBA{0x09, 0x44, 0x47, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000025",
		GameRef:     "openpak-outerwear-nether-cloak",
		Slot:        "persona_outerwear",
		Name:        "Ember Forge Coat",
		Description: "Heavy charcoal forge coat stitched with glowing golden-orange hearth trim.",
		Price:       110,
		Rarity:      "epic",
		Primary:     color.RGBA{0x2D, 0x1F, 0x24, 0xFF},
		Accent:      color.RGBA{0xF9, 0x73, 0x16, 0xFF},
		Trim:        color.RGBA{0x7C, 0x2D, 0x12, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000026",
		GameRef:     "openpak-bottom-crafter-pants",
		Slot:        "persona_bottom",
		Name:        "Utility Crafter Cargo",
		Description: "Reinforced olive work trousers complete with tool belt and knee guards.",
		Price:       50,
		Rarity:      "common",
		Primary:     color.RGBA{0x3F, 0x5E, 0x42, 0xFF},
		Accent:      color.RGBA{0xD9, 0xA0, 0x5B, 0xFF},
		Trim:        color.RGBA{0x23, 0x38, 0x25, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000027",
		GameRef:     "openpak-feet-frost-boots",
		Slot:        "persona_feet",
		Name:        "Glacier Strider Boots",
		Description: "Fur-lined winter expedition boots plated with frost-blue ice steel.",
		Price:       60,
		Rarity:      "rare",
		Primary:     color.RGBA{0x25, 0x63, 0xEB, 0xFF},
		Accent:      color.RGBA{0xE0, 0xF2, 0xFE, 0xFF},
		Trim:        color.RGBA{0x1E, 0x3A, 0x8A, 0xFF},
		AssetExt:    "zip",
		SeasonStart: "12-01",
		SeasonEnd:   "02-28",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000028",
		GameRef:     "openpak-hand-gauntlets",
		Slot:        "persona_hand",
		Name:        "Gilded Builder Gauntlets",
		Description: "Armored slate crafting gauntlets accented with polished gold knuckles.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0x47, 0x55, 0x69, 0xFF},
		Accent:      color.RGBA{0xFB, 0xBF, 0x24, 0xFF},
		Trim:        color.RGBA{0x1E, 0x29, 0x3B, 0xFF},
		AssetExt:    "zip",
	},

	// --- Custom Emotes (5 items) ---
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000029",
		GameRef:     "openpak-emote-victory",
		Slot:        "persona_emote",
		Name:        "Victory Jump Emote",
		Description: "Celebratory double-jump fist pump for finishing a tough build or boss fight.",
		Price:       60,
		Rarity:      "rare",
		Primary:     color.RGBA{0x10, 0xB9, 0x81, 0xFF},
		Accent:      color.RGBA{0xFD, 0xE0, 0x47, 0xFF},
		Trim:        color.RGBA{0x06, 0x5F, 0x46, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000030",
		GameRef:     "openpak-emote-salute",
		Slot:        "persona_emote",
		Name:        "Pickaxe Salute Emote",
		Description: "Crisp explorer's salute to greet fellow players entering your world.",
		Price:       50,
		Rarity:      "common",
		Primary:     color.RGBA{0x02, 0x84, 0xC7, 0xFF},
		Accent:      color.RGBA{0xBA, 0xE6, 0xFD, 0xFF},
		Trim:        color.RGBA{0x07, 0x59, 0x85, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000031",
		GameRef:     "openpak-emote-campfire",
		Slot:        "persona_emote",
		Name:        "Campfire Rest Emote",
		Description: "Take a seat and warm your hands by the fire with your co-op squad.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0xEA, 0x58, 0x0C, 0xFF},
		Accent:      color.RGBA{0xFE, 0xD7, 0xAA, 0xFF},
		Trim:        color.RGBA{0x7C, 0x2D, 0x12, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000032",
		GameRef:     "openpak-emote-spin",
		Slot:        "persona_emote",
		Name:        "Star Spin Emote",
		Description: "Full 360-degree twirl and wave to show off your cape in style.",
		Price:       80,
		Rarity:      "rare",
		Primary:     color.RGBA{0x93, 0x33, 0xEA, 0xFF},
		Accent:      color.RGBA{0xF0, 0xAB, 0xFC, 0xFF},
		Trim:        color.RGBA{0x58, 0x1C, 0x87, 0xFF},
		AssetExt:    "zip",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000033",
		GameRef:     "openpak-emote-applause",
		Slot:        "persona_emote",
		Name:        "Standing Ovation Emote",
		Description: "Rhythmic applause emote to cheer on your friends' builds.",
		Price:       50,
		Rarity:      "common",
		Primary:     color.RGBA{0xD9, 0x77, 0x06, 0xFF},
		Accent:      color.RGBA{0xFE, 0xF0, 0x8A, 0xFF},
		Trim:        color.RGBA{0x78, 0x35, 0x0F, 0xFF},
		AssetExt:    "zip",
	},

	// --- Resource / Texture Packs (.mcpack, 4 items) ---
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000034",
		GameRef:     "openpak-pack-clean-ui",
		Slot:        "resource_pack",
		Name:        "OpenPak Clean Dark UI Pack",
		Description: "Original dark-slate HUD, hotbar, and clean crosshair resource pack.",
		Price:       80,
		Rarity:      "rare",
		Primary:     color.RGBA{0x0F, 0x17, 0x2A, 0xFF},
		Accent:      color.RGBA{0x2D, 0xD4, 0xBF, 0xFF},
		Trim:        color.RGBA{0x33, 0x41, 0x55, 0xFF},
		AssetExt:    "mcpack",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000035",
		GameRef:     "openpak-pack-lowfire",
		Slot:        "resource_pack",
		Name:        "Low-Fire Arena Pack",
		Description: "Streamlined low-profile fire overlay and crisp sightlines for Nether and PvP runs.",
		Price:       70,
		Rarity:      "rare",
		Primary:     color.RGBA{0xDC, 0x26, 0x26, 0xFF},
		Accent:      color.RGBA{0xFB, 0xBF, 0x24, 0xFF},
		Trim:        color.RGBA{0x7F, 0x1D, 0x1D, 0xFF},
		AssetExt:    "mcpack",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000036",
		GameRef:     "openpak-pack-cozy-autumn",
		Slot:        "resource_pack",
		Name:        "Cozy Autumn Foliage Pack",
		Description: "Warm maple-red, amber, and golden-ochre biome foliage palette for your worlds.",
		Price:       100,
		Rarity:      "epic",
		Primary:     color.RGBA{0xC2, 0x41, 0x0C, 0xFF},
		Accent:      color.RGBA{0xFA, 0xCC, 0x15, 0xFF},
		Trim:        color.RGBA{0x7C, 0x2D, 0x12, 0xFF},
		AssetExt:    "mcpack",
		SeasonStart: "09-01",
		SeasonEnd:   "11-30",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000037",
		GameRef:     "openpak-pack-winter-frost",
		Slot:        "resource_pack",
		Name:        "Winter Frost Overworld Pack",
		Description: "Frosted conifer foliage, crisp glacier grass tones, and snowy sky highlights.",
		Price:       100,
		Rarity:      "epic",
		Primary:     color.RGBA{0x03, 0x69, 0xA1, 0xFF},
		Accent:      color.RGBA{0xE0, 0xF2, 0xFE, 0xFF},
		Trim:        color.RGBA{0x0C, 0x4A, 0x6E, 0xFF},
		AssetExt:    "mcpack",
		SeasonStart: "12-01",
		SeasonEnd:   "02-28",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000047",
		GameRef:     "openpak-pack-spring-bloom",
		Slot:        "resource_pack",
		Name:        "Spring Blossom Foliage Pack",
		Description: "Fresh sakura pink and meadow-emerald spring foliage colormap for your worlds.",
		Price:       100,
		Rarity:      "epic",
		Primary:     color.RGBA{0x34, 0xD3, 0x99, 0xFF},
		Accent:      color.RGBA{0xF9, 0xA8, 0xD4, 0xFF},
		Trim:        color.RGBA{0x06, 0x5F, 0x46, 0xFF},
		AssetExt:    "mcpack",
		SeasonStart: "03-01",
		SeasonEnd:   "05-31",
	},

	// --- Playable World Templates (.mctemplate, 4 items) ---
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000038",
		GameRef:     "openpak-world-skyblock",
		Slot:        "world_template",
		Name:        "OpenPak Skyblock Island",
		Description: "Playable survival challenge world template pre-configured for solo or co-op Skyblock.",
		Price:       125,
		Rarity:      "epic",
		Primary:     color.RGBA{0x16, 0xA3, 0x4A, 0xFF},
		Accent:      color.RGBA{0x38, 0xBD, 0xF8, 0xFF},
		Trim:        color.RGBA{0x78, 0x35, 0x0F, 0xFF},
		AssetExt:    "mctemplate",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000039",
		GameRef:     "openpak-world-parkour",
		Slot:        "world_template",
		Name:        "Skyline Parkour Gauntlet",
		Description: "Multiplayer adventure-mode parkour world template tuned for friendly races.",
		Price:       100,
		Rarity:      "rare",
		Primary:     color.RGBA{0x0E, 0xA5, 0xE9, 0xFF},
		Accent:      color.RGBA{0xFD, 0xE0, 0x47, 0xFF},
		Trim:        color.RGBA{0x1E, 0x3A, 0x8A, 0xFF},
		AssetExt:    "mctemplate",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000040",
		GameRef:     "openpak-world-redstone",
		Slot:        "world_template",
		Name:        "Redstone Engineer's Lab",
		Description: "Always-day creative flatworld laboratory ready for contraptions and testing.",
		Price:       90,
		Rarity:      "rare",
		Primary:     color.RGBA{0xB9, 0x1C, 0x1C, 0xFF},
		Accent:      color.RGBA{0xF8, 0xFA, 0xFC, 0xFF},
		Trim:        color.RGBA{0x45, 0x0A, 0x0A, 0xFF},
		AssetExt:    "mctemplate",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000041",
		GameRef:     "openpak-world-harbor",
		Slot:        "world_template",
		Name:        "OpenPak Harbor Village",
		Description: "Curated coastal archipelago survival seed ideal for building a shared friend town.",
		Price:       150,
		Rarity:      "legendary",
		Primary:     color.RGBA{0x0D, 0x94, 0x88, 0xFF},
		Accent:      color.RGBA{0xFB, 0xBF, 0x24, 0xFF},
		Trim:        color.RGBA{0x13, 0x4E, 0x4A, 0xFF},
		AssetExt:    "mctemplate",
	},

	// --- Behavior Packs / Add-Ons (.mcaddon, 3 items) ---
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000042",
		GameRef:     "openpak-addon-recipes",
		Slot:        "addon",
		Name:        "Builder's QoL Recipes Add-On",
		Description: "Adds balanced crafting recipes for saddles, name tags, glow ink, and reversible stone slabs.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0xB4, 0x53, 0x09, 0xFF},
		Accent:      color.RGBA{0x34, 0xD3, 0x99, 0xFF},
		Trim:        color.RGBA{0x45, 0x1A, 0x03, 0xFF},
		AssetExt:    "mcaddon",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000043",
		GameRef:     "openpak-addon-campfire-heal",
		Slot:        "addon",
		Name:        "Cozy Campfire Rest Add-On",
		Description: "Adds hearth helper functions to grant gentle regeneration and clear rain around camp.",
		Price:       90,
		Rarity:      "rare",
		Primary:     color.RGBA{0xDC, 0x58, 0x19, 0xFF},
		Accent:      color.RGBA{0xFE, 0xF0, 0x8A, 0xFF},
		Trim:        color.RGBA{0x6C, 0x25, 0x0B, 0xFF},
		AssetExt:    "mcaddon",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000044",
		GameRef:     "openpak-addon-fireworks",
		Slot:        "addon",
		Name:        "Festival Fireworks Kit Add-On",
		Description: "Adds celebration firework launch functions and bulk paper-rocket recipes for events.",
		Price:       80,
		Rarity:      "rare",
		Primary:     color.RGBA{0xDB, 0x27, 0x77, 0xFF},
		Accent:      color.RGBA{0x38, 0xBD, 0xF8, 0xFF},
		Trim:        color.RGBA{0x83, 0x18, 0x43, 0xFF},
		AssetExt:    "mcaddon",
		SeasonStart: "06-01",
		SeasonEnd:   "08-31",
	},
}

func init() {
	Catalog = append(Catalog, ExtraCatalog...)
}

// BuildAsset builds the real downloadable Bedrock asset bytes for any item in Catalog.
func BuildAsset(it Item) []byte {
	switch it.Slot {
	case "persona_capes":
		return RenderCapePNG(it.Primary, it.Accent, it.Trim)
	case "skin_pack":
		return BuildSkinPackZip(it)
	case "persona_emote":
		return BuildEmoteZip(it)
	case "resource_pack":
		return BuildResourcePackZip(it)
	case "world_template":
		return BuildWorldTemplateZip(it)
	case "addon":
		return BuildAddonZip(it)
	default:
		// Character Creator persona_* piece bundle.
		return BuildPersonaPieceZip(it)
	}
}

// BuildSkinPackZip builds a valid Bedrock skin pack ZIP with 4 distinct themed
// 64x64 skins, manifest.json, skins.json, and texts/en_US.lang.
func BuildSkinPackZip(it Item) []byte {
	if it.GameRef == "openpak-skinpack-explorers" {
		return BuildExplorersSkinPackZip(it)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	type skinDef struct {
		name string
		file string
		body color.RGBA
		trim color.RGBA
	}
	var skins []skinDef
	switch it.GameRef {
	case "openpak-skinpack-builders":
		skins = []skinDef{
			{"OpenPak Architect", "architect.png", color.RGBA{0xC2, 0x7A, 0x2C, 0xFF}, color.RGBA{0xF5, 0xD7, 0x6E, 0xFF}},
			{"Stone Mason", "mason.png", color.RGBA{0x64, 0x74, 0x8B, 0xFF}, color.RGBA{0xE2, 0xE8, 0xF0, 0xFF}},
			{"Timber Wright", "wright.png", color.RGBA{0x7C, 0x4A, 0x24, 0xFF}, color.RGBA{0x34, 0xD3, 0x99, 0xFF}},
			{"Blueprint Engineer", "blueprint.png", color.RGBA{0x1D, 0x4E, 0xD8, 0xFF}, color.RGBA{0xBF, 0xDB, 0xFE, 0xFF}},
		}
	case "openpak-skinpack-nether":
		skins = []skinDef{
			{"Ember Knight", "ember_knight.png", color.RGBA{0x8F, 0x1D, 0x21, 0xFF}, color.RGBA{0xFF, 0x9F, 0x1C, 0xFF}},
			{"Basalt Scout", "basalt_scout.png", color.RGBA{0x3F, 0x3F, 0x46, 0xFF}, color.RGBA{0xF9, 0x73, 0x16, 0xFF}},
			{"Quartz Alchemist", "quartz.png", color.RGBA{0xE7, 0xE5, 0xE4, 0xFF}, color.RGBA{0xDC, 0x26, 0x26, 0xFF}},
			{"Crimson Strider", "strider.png", color.RGBA{0x9F, 0x12, 0x39, 0xFF}, color.RGBA{0xFD, 0xE0, 0x47, 0xFF}},
		}
	case "openpak-skinpack-deepdark":
		skins = []skinDef{
			{"Sculk Seeker", "sculk.png", color.RGBA{0x0D, 0x2B, 0x36, 0xFF}, color.RGBA{0x28, 0xE7, 0xDE, 0xFF}},
			{"Lantern Delver", "delver.png", color.RGBA{0x1E, 0x29, 0x3B, 0xFF}, color.RGBA{0xFB, 0xBF, 0x24, 0xFF}},
			{"Amethyst Keeper", "amethyst.png", color.RGBA{0x58, 0x1C, 0x87, 0xFF}, color.RGBA{0xE8, 0x79, 0xF9, 0xFF}},
			{"Echo Ranger", "echo.png", color.RGBA{0x0F, 0x4C, 0x5C, 0xFF}, color.RGBA{0x67, 0xE8, 0xF9, 0xFF}},
		}
	case "openpak-skinpack-cozy":
		skins = []skinDef{
			{"Hearth Baker", "baker.png", color.RGBA{0xF5, 0xF0, 0xE6, 0xFF}, color.RGBA{0xC2, 0x41, 0x0C, 0xFF}},
			{"Orchard Gardener", "gardener.png", color.RGBA{0x4E, 0x8A, 0x52, 0xFF}, color.RGBA{0xF7, 0xDF, 0xA4, 0xFF}},
			{"Meadow Beekeeper", "beekeeper.png", color.RGBA{0xCA, 0x8A, 0x04, 0xFF}, color.RGBA{0x1C, 0x19, 0x17, 0xFF}},
			{"Pier Angler", "angler.png", color.RGBA{0x03, 0x69, 0xA1, 0xFF}, color.RGBA{0xFB, 0xBF, 0x24, 0xFF}},
		}
	default:
		skins = []skinDef{
			{"8-Bit Paladin", "paladin.png", color.RGBA{0x5B, 0x21, 0xB6, 0xFF}, color.RGBA{0x38, 0xBD, 0xF8, 0xFF}},
			{"Synth Mage", "synth_mage.png", color.RGBA{0xA2, 0x1C, 0xAF, 0xFF}, color.RGBA{0x22, 0xD3, 0xEE, 0xFF}},
			{"Neon Ranger", "neon_ranger.png", color.RGBA{0x0F, 0x76, 0x6E, 0xFF}, color.RGBA{0xEC, 0x48, 0x99, 0xFF}},
			{"Starlight Pilot", "star_pilot.png", color.RGBA{0x1E, 0x3A, 0x8A, 0xFF}, color.RGBA{0xFD, 0xE0, 0x47, 0xFF}},
		}
	}

	modUUID := strings.Replace(it.ID, "-9001-", "-9002-", 1)
	manifest := map[string]any{
		"format_version": 1,
		"header": map[string]any{
			"name":    it.Name,
			"uuid":    it.ID,
			"version": []int{1, 0, 0},
		},
		"modules": []map[string]any{{
			"type":    "skin_pack",
			"uuid":    modUUID,
			"version": []int{1, 0, 0},
		}},
	}
	writeZipJSON(zw, "manifest.json", manifest)

	serialize := strings.ReplaceAll(strings.Title(strings.ReplaceAll(it.GameRef, "-", " ")), " ", "")
	entries := make([]map[string]any, 0, len(skins))
	var lang strings.Builder
	fmt.Fprintf(&lang, "skinpack.%s=%s\n", serialize, it.Name)
	for _, sk := range skins {
		entries = append(entries, map[string]any{
			"localization_name": sk.name,
			"geometry":          "geometry.humanoid.custom",
			"texture":           sk.file,
			"type":              "free",
		})
		fmt.Fprintf(&lang, "skin.%s.%s=%s\n", serialize, sk.name, sk.name)
		writeZipBytes(zw, sk.file, renderSimpleSkinPNG(sk.body, sk.trim))
	}
	writeZipJSON(zw, "skins.json", map[string]any{
		"serialize_name":    serialize,
		"localization_name": serialize,
		"skins":             entries,
	})
	writeZipBytes(zw, "texts/en_US.lang", []byte(lang.String()))
	_ = zw.Close()
	return buf.Bytes()
}

// BuildPersonaPieceZip creates a valid Bedrock Character Creator piece archive
// containing manifest.json, <ref>.meta.json, geometry.json, and a 64x64 texture.
func BuildPersonaPieceZip(it Item) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	modUUID := strings.Replace(it.ID, "-9001-", "-9003-", 1)
	writeZipJSON(zw, "manifest.json", map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":               it.Name,
			"description":        it.Description,
			"uuid":               it.ID,
			"version":            []int{1, 0, 0},
			"min_engine_version": []int{1, 21, 0},
		},
		"modules": []map[string]any{{
			"type":    "persona_piece",
			"uuid":    modUUID,
			"version": []int{1, 0, 0},
		}},
	})
	writeZipJSON(zw, it.GameRef+".meta.json", map[string]any{
		"piece_id":     it.ID,
		"piece_type":   it.Slot,
		"zone":         []string{it.Slot},
		"texture_sources": []map[string]any{{
			"texture": "texture.png",
		}},
		"geometry_sources": []map[string]any{{
			"geometry": "geometry.json",
		}},
	})
	writeZipJSON(zw, "geometry.json", map[string]any{
		"format_version": "1.12.0",
		"minecraft:geometry": []map[string]any{{
			"description": map[string]any{
				"identifier":     "geometry.openpak." + strings.ReplaceAll(it.GameRef, "-", "_"),
				"texture_width":  64,
				"texture_height": 64,
			},
			"bones": []map[string]any{{
				"name":  "body",
				"pivot": []float64{0, 24, 0},
				"cubes": []map[string]any{{
					"origin": []float64{-4, 12, -2},
					"size":   []float64{8, 12, 4},
					"uv":     []int{16, 16},
				}},
			}},
		}},
	})
	writeZipBytes(zw, "texture.png", renderSimpleSkinPNG(it.Primary, it.Accent))
	writeZipBytes(zw, "texts/en_US.lang", []byte(fmt.Sprintf("persona.%s.title=%s\n", it.GameRef, it.Name)))
	_ = zw.Close()
	return buf.Bytes()
}

// BuildEmoteZip creates a valid Bedrock persona_emote archive with keyframe
// bone animations, manifest.json, and localization.
func BuildEmoteZip(it Item) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	modUUID := strings.Replace(it.ID, "-9001-", "-9004-", 1)
	writeZipJSON(zw, "manifest.json", map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":               it.Name,
			"description":        it.Description,
			"uuid":               it.ID,
			"version":            []int{1, 0, 0},
			"min_engine_version": []int{1, 21, 0},
		},
		"modules": []map[string]any{{
			"type":    "persona_piece",
			"uuid":    modUUID,
			"version": []int{1, 0, 0},
		}},
	})

	animName := "animation.player." + strings.ReplaceAll(it.GameRef, "-", "_")
	var bones map[string]any
	switch it.GameRef {
	case "openpak-emote-victory":
		bones = map[string]any{
			"root":     map[string]any{"position": map[string]any{"0.0": []float64{0, 0, 0}, "0.35": []float64{0, 6, 0}, "0.7": []float64{0, 0, 0}, "1.1": []float64{0, 8, 0}, "1.5": []float64{0, 0, 0}}},
			"rightArm": map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.35": []float64{-160, 0, 18}, "1.1": []float64{-170, 0, 22}, "1.5": []float64{0, 0, 0}}},
			"leftArm":  map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.35": []float64{-160, 0, -18}, "1.1": []float64{-170, 0, -22}, "1.5": []float64{0, 0, 0}}},
		}
	case "openpak-emote-salute":
		bones = map[string]any{
			"rightArm": map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.3": []float64{-115, -25, 10}, "1.3": []float64{-115, -25, 10}, "1.7": []float64{0, 0, 0}}},
			"head":     map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.4": []float64{-8, 0, 0}, "1.3": []float64{-8, 0, 0}, "1.7": []float64{0, 0, 0}}},
		}
	case "openpak-emote-campfire":
		bones = map[string]any{
			"root":     map[string]any{"position": map[string]any{"0.0": []float64{0, 0, 0}, "0.5": []float64{0, -8, 0}, "2.0": []float64{0, -8, 0}, "2.5": []float64{0, 0, 0}}},
			"rightLeg": map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.5": []float64{-75, 18, 0}, "2.0": []float64{-75, 18, 0}, "2.5": []float64{0, 0, 0}}},
			"leftLeg":  map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.5": []float64{-75, -18, 0}, "2.0": []float64{-75, -18, 0}, "2.5": []float64{0, 0, 0}}},
		}
	case "openpak-emote-spin":
		bones = map[string]any{
			"root":     map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.9": []float64{0, 360, 0}, "1.4": []float64{0, 360, 0}}},
			"rightArm": map[string]any{"rotation": map[string]any{"0.0": []float64{0, 0, 0}, "0.45": []float64{-90, 0, 45}, "1.1": []float64{-140, 0, 20}, "1.4": []float64{0, 0, 0}}},
		}
	default:
		bones = map[string]any{
			"rightArm": map[string]any{"rotation": map[string]any{"0.0": []float64{-55, -22, 0}, "0.25": []float64{-55, -5, 0}, "0.5": []float64{-55, -22, 0}, "0.75": []float64{-55, -5, 0}, "1.0": []float64{0, 0, 0}}},
			"leftArm":  map[string]any{"rotation": map[string]any{"0.0": []float64{-55, 22, 0}, "0.25": []float64{-55, 5, 0}, "0.5": []float64{-55, 22, 0}, "0.75": []float64{-55, 5, 0}, "1.0": []float64{0, 0, 0}}},
		}
	}
	writeZipJSON(zw, "emote.animation.json", map[string]any{
		"format_version": "1.8.0",
		"animations": map[string]any{
			animName: map[string]any{
				"animation_length": 1.8,
				"bones":            bones,
			},
		},
	})
	writeZipBytes(zw, "pack_icon.png", RenderItemPreviewPNG(it))
	writeZipBytes(zw, "texts/en_US.lang", []byte(fmt.Sprintf("emote.%s.title=%s\n", it.GameRef, it.Name)))
	_ = zw.Close()
	return buf.Bytes()
}

// BuildResourcePackZip creates a valid Bedrock .mcpack resource pack ZIP with
// manifest.json, pack_icon.png, and themed textures/colormap overrides.
func BuildResourcePackZip(it Item) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	modUUID := strings.Replace(it.ID, "-9001-", "-9005-", 1)
	writeZipJSON(zw, "manifest.json", map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":               it.Name,
			"description":        it.Description,
			"uuid":               it.ID,
			"version":            []int{1, 0, 0},
			"min_engine_version": []int{1, 21, 0},
		},
		"modules": []map[string]any{{
			"type":        "resources",
			"description": it.Description,
			"uuid":        modUUID,
			"version":     []int{1, 0, 0},
		}},
	})
	writeZipBytes(zw, "pack_icon.png", RenderItemPreviewPNG(it))

	switch it.GameRef {
	case "openpak-pack-clean-ui":
		writeZipJSON(zw, "ui/_global_variables.json", map[string]any{
			"$openpak_dark_bg":     []float64{0.06, 0.09, 0.16, 0.92},
			"$openpak_accent_teal": []float64{0.18, 0.83, 0.75, 1.0},
		})
		writeZipBytes(zw, "textures/ui/crosshair.png", renderCrosshairPNG(it.Accent))
	case "openpak-pack-lowfire":
		writeZipBytes(zw, "textures/blocks/fire_0.png", renderLowFirePNG(it.Primary, it.Accent))
		writeZipBytes(zw, "textures/blocks/fire_1.png", renderLowFirePNG(it.Accent, it.Primary))
	default:
		// Biome foliage & grass colormap tint (256x256 PNG).
		writeZipBytes(zw, "textures/colormap/foliage.png", renderColormapPNG(it.Primary, it.Accent))
		writeZipBytes(zw, "textures/colormap/grass.png", renderColormapPNG(it.Primary, it.Trim))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// BuildWorldTemplateZip creates a valid Bedrock .mctemplate archive containing
// manifest.json, levelname.txt, world_icon.jpeg, and a valid little-endian
// Bedrock NBT level.dat header + compound payload.
func BuildWorldTemplateZip(it Item) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	modUUID := strings.Replace(it.ID, "-9001-", "-9006-", 1)
	writeZipJSON(zw, "manifest.json", map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":               it.Name,
			"description":        it.Description,
			"uuid":               it.ID,
			"version":            []int{1, 0, 0},
			"base_game_version":  []int{1, 26, 71},
			"lock_template_options": false,
		},
		"modules": []map[string]any{{
			"type":        "world_template",
			"description": it.Description,
			"uuid":        modUUID,
			"version":     []int{1, 0, 0},
		}},
	})
	writeZipBytes(zw, "levelname.txt", []byte(it.Name))

	// Render a crisp 128x128 JPEG world icon.
	var jpgBuf bytes.Buffer
	if im, err := png.Decode(bytes.NewReader(RenderItemPreviewPNG(it))); err == nil {
		_ = jpeg.Encode(&jpgBuf, im, &jpeg.Options{Quality: 90})
		writeZipBytes(zw, "world_icon.jpeg", jpgBuf.Bytes())
	}

	// Deterministic seed & game mode per world template.
	var seed int64 = 20261220
	var gameType int32 = 0 // 0=Survival, 1=Creative, 2=Adventure
	var genType int32 = 1  // 1=Infinite, 2=Flat
	switch it.GameRef {
	case "openpak-world-skyblock":
		seed, gameType, genType = 404991001, 0, 2
	case "openpak-world-parkour":
		seed, gameType, genType = 512004200, 2, 2
	case "openpak-world-redstone":
		seed, gameType, genType = 13371337, 1, 2
	case "openpak-world-harbor":
		seed, gameType, genType = 884210912, 0, 1
	}
	writeZipBytes(zw, "level.dat", buildBedrockLevelDat(it.Name, seed, gameType, genType))
	_ = zw.Close()
	return buf.Bytes()
}

// BuildAddonZip creates a valid Bedrock .mcaddon behavior pack archive with
// manifest.json, pack_icon.png, and functional recipes or mcfunction files.
func BuildAddonZip(it Item) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	modUUID := strings.Replace(it.ID, "-9001-", "-9007-", 1)
	writeZipJSON(zw, "manifest.json", map[string]any{
		"format_version": 2,
		"header": map[string]any{
			"name":               it.Name,
			"description":        it.Description,
			"uuid":               it.ID,
			"version":            []int{1, 0, 0},
			"min_engine_version": []int{1, 21, 0},
		},
		"modules": []map[string]any{{
			"type":        "data",
			"description": it.Description,
			"uuid":        modUUID,
			"version":     []int{1, 0, 0},
		}},
	})
	writeZipBytes(zw, "pack_icon.png", RenderItemPreviewPNG(it))

	switch it.GameRef {
	case "openpak-addon-recipes":
		writeZipJSON(zw, "recipes/openpak_saddle.json", map[string]any{
			"format_version": "1.20.10",
			"minecraft:recipe_shaped": map[string]any{
				"description": map[string]any{"identifier": "openpak:craftable_saddle"},
				"tags":        []string{"crafting_table"},
				"pattern":     []string{"LLL", "LIL", "S S"},
				"key": map[string]any{
					"L": map[string]any{"item": "minecraft:leather"},
					"I": map[string]any{"item": "minecraft:iron_ingot"},
					"S": map[string]any{"item": "minecraft:string"},
				},
				"result": map[string]any{"item": "minecraft:saddle", "count": 1},
			},
		})
		writeZipJSON(zw, "recipes/openpak_nametag.json", map[string]any{
			"format_version": "1.20.10",
			"minecraft:recipe_shaped": map[string]any{
				"description": map[string]any{"identifier": "openpak:craftable_nametag"},
				"tags":        []string{"crafting_table"},
				"pattern":     []string{"  S", " P ", "I  "},
				"key": map[string]any{
					"S": map[string]any{"item": "minecraft:string"},
					"P": map[string]any{"item": "minecraft:paper"},
					"I": map[string]any{"item": "minecraft:iron_ingot"},
				},
				"result": map[string]any{"item": "minecraft:name_tag", "count": 1},
			},
		})
	case "openpak-addon-campfire-heal":
		writeZipBytes(zw, "functions/campfire_rest.mcfunction", []byte(
			"effect @a regeneration 15 0 true\n"+
				"effect @a saturation 5 0 true\n"+
				"weather clear\n"+
				"title @a actionbar §aRested by the OpenPak Campfire!\n",
		))
	default:
		writeZipBytes(zw, "functions/celebrate.mcfunction", []byte(
			"summon fireworks_rocket ~ ~2 ~\n"+
				"summon fireworks_rocket ~2 ~2 ~\n"+
				"summon fireworks_rocket ~-2 ~2 ~\n"+
				"title @a actionbar §eOpenPak Festival Fireworks!\n",
		))
		writeZipJSON(zw, "recipes/openpak_fireworks_bundle.json", map[string]any{
			"format_version": "1.20.10",
			"minecraft:recipe_shapeless": map[string]any{
				"description": map[string]any{"identifier": "openpak:festival_fireworks"},
				"tags":        []string{"crafting_table"},
				"ingredients": []map[string]any{
					{"item": "minecraft:paper"},
					{"item": "minecraft:gunpowder"},
					{"item": "minecraft:glowstone_dust"},
				},
				"result": map[string]any{"item": "minecraft:firework_rocket", "count": 6},
			},
		})
	}
	_ = zw.Close()
	return buf.Bytes()
}

// buildBedrockLevelDat emits a minimal valid Bedrock little-endian NBT level.dat
// (storageVersion=10, 4-byte payload length, root compound with LevelName,
// RandomSeed, GameType, Generator, StorageVersion, NetworkVersion).
func buildBedrockLevelDat(name string, seed int64, gameType, generator int32) []byte {
	var nbt bytes.Buffer
	writeStr := func(s string) {
		_ = binary.Write(&nbt, binary.LittleEndian, uint16(len(s)))
		nbt.WriteString(s)
	}
	writeInt := func(k string, v int32) {
		nbt.WriteByte(3) // TAG_Int
		writeStr(k)
		_ = binary.Write(&nbt, binary.LittleEndian, v)
	}
	writeLong := func(k string, v int64) {
		nbt.WriteByte(4) // TAG_Long
		writeStr(k)
		_ = binary.Write(&nbt, binary.LittleEndian, v)
	}
	writeString := func(k, v string) {
		nbt.WriteByte(8) // TAG_String
		writeStr(k)
		writeStr(v)
	}

	nbt.WriteByte(10) // TAG_Compound root
	writeStr("")
	writeString("LevelName", name)
	writeLong("RandomSeed", seed)
	writeInt("GameType", gameType)
	writeInt("Generator", generator)
	writeInt("StorageVersion", 10)
	writeInt("NetworkVersion", 786)
	writeInt("Difficulty", 2)
	writeInt("commandsEnabled", 1)
	nbt.WriteByte(0) // TAG_End

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(10))
	_ = binary.Write(&out, binary.LittleEndian, uint32(nbt.Len()))
	out.Write(nbt.Bytes())
	return out.Bytes()
}

// RenderItemPreviewPNG renders a distinct, crisp 128x128 preview thumbnail
// tailored to each Bedrock item category (cape, skin bust, persona accessory,
// emote figure, resource cube, world island, or add-on emblem).
func RenderItemPreviewPNG(it Item) []byte {
	if it.Slot == "persona_capes" {
		return RenderPreviewPNG(it.Primary, it.Accent, it.Trim)
	}
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	// Dark slate rounded-feel backdrop with subtle border glow.
	bg := color.RGBA{0x10, 0x15, 0x20, 0xFF}
	border := it.Trim
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			c := bg
			if x < 3 || x >= 125 || y < 3 || y >= 125 {
				c = border
			}
			img.SetRGBA(x, y, c)
		}
	}
	rect := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x >= 0 && x < 128 && y >= 0 && y < 128 {
					img.SetRGBA(x, y, c)
				}
			}
		}
	}

	switch it.Slot {
	case "skin_pack":
		// Voxel explorer bust (head + shoulders + chest crest).
		skin := color.RGBA{0xE2, 0xB8, 0x92, 0xFF}
		rect(42, 18, 86, 58, skin)       // head
		rect(42, 18, 86, 28, it.Trim)    // hair/helm
		rect(48, 34, 58, 42, it.Accent)  // left eye/visor
		rect(70, 34, 80, 42, it.Accent)  // right eye/visor
		rect(28, 60, 100, 114, it.Primary) // torso + shoulders
		rect(50, 74, 78, 96, it.Accent)  // emblem
	case "persona_head", "persona_hood":
		// Crown / hat silhouette.
		rect(24, 62, 104, 94, it.Primary)
		rect(24, 38, 42, 62, it.Primary)
		rect(55, 28, 73, 62, it.Primary)
		rect(86, 38, 104, 62, it.Primary)
		rect(24, 84, 104, 96, it.Trim)
		rect(58, 68, 70, 80, it.Accent)
	case "persona_face_accessory":
		// Goggles / visor silhouette.
		rect(18, 48, 110, 78, it.Trim)
		rect(24, 52, 58, 74, it.Primary)
		rect(70, 52, 104, 74, it.Primary)
		rect(28, 56, 54, 70, it.Accent)
		rect(74, 56, 100, 70, it.Accent)
	case "persona_back":
		// Wings / backpack silhouette.
		rect(16, 28, 54, 92, it.Primary)
		rect(74, 28, 112, 92, it.Primary)
		rect(24, 38, 46, 80, it.Accent)
		rect(82, 38, 104, 80, it.Accent)
		rect(48, 36, 80, 96, it.Trim)
	case "persona_top", "persona_outerwear":
		// Jacket / coat silhouette.
		rect(20, 28, 108, 62, it.Primary)
		rect(34, 28, 94, 106, it.Primary)
		rect(58, 28, 70, 106, it.Trim)
		rect(44, 48, 56, 60, it.Accent)
	case "persona_bottom":
		// Trousers silhouette.
		rect(32, 22, 96, 48, it.Trim)
		rect(32, 48, 60, 108, it.Primary)
		rect(68, 48, 96, 108, it.Primary)
		rect(36, 62, 56, 74, it.Accent)
	case "persona_feet":
		// Twin expedition boots.
		rect(24, 34, 56, 98, it.Primary)
		rect(72, 34, 104, 98, it.Primary)
		rect(20, 82, 58, 102, it.Trim)
		rect(70, 82, 108, 102, it.Trim)
		rect(24, 34, 56, 46, it.Accent)
		rect(72, 34, 104, 46, it.Accent)
	case "persona_hand":
		// Armored gauntlet silhouette.
		rect(38, 28, 90, 98, it.Primary)
		rect(34, 78, 94, 100, it.Trim)
		rect(44, 44, 84, 58, it.Accent)
	case "persona_emote":
		// Celebratory star-pose figure.
		rect(54, 22, 74, 42, it.Accent)
		rect(48, 44, 80, 80, it.Primary)
		rect(22, 30, 48, 46, it.Primary)
		rect(80, 30, 106, 46, it.Primary)
		rect(44, 80, 58, 108, it.Trim)
		rect(70, 80, 84, 108, it.Trim)
	case "resource_pack":
		// Voxel block cube icon with layered top & side.
		rect(24, 26, 104, 52, it.Accent)
		rect(24, 52, 104, 102, it.Primary)
		rect(24, 52, 64, 102, it.Trim)
		rect(48, 64, 80, 88, it.Accent)
	case "world_template":
		// Floating voxel island with tree & water.
		rect(22, 58, 106, 76, it.Primary)
		rect(30, 76, 98, 92, it.Trim)
		rect(44, 92, 84, 106, it.Trim)
		rect(58, 36, 70, 58, color.RGBA{0x78, 0x35, 0x0F, 0xFF})
		rect(42, 18, 86, 40, it.Accent)
	default:
		// Add-on gear / command block emblem.
		rect(26, 26, 102, 102, it.Trim)
		rect(34, 34, 94, 94, it.Primary)
		for dy := -20; dy <= 20; dy++ {
			for dx := -20; dx <= 20; dx++ {
				if abs(dx)+abs(dy) <= 20 {
					img.SetRGBA(64+dx, 64+dy, it.Accent)
				}
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func renderCrosshairPNG(accent color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := 3; i < 13; i++ {
		img.SetRGBA(i, 7, accent)
		img.SetRGBA(7, i, accent)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func renderLowFirePNG(c1, c2 color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 10; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if (x+y)%2 == 0 {
				img.SetRGBA(x, y, c1)
			} else {
				img.SetRGBA(x, y, c2)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func renderColormapPNG(c1, c2 color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			t := float64(x+y) / 510.0
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(float64(c1.R)*(1-t) + float64(c2.R)*t),
				G: uint8(float64(c1.G)*(1-t) + float64(c2.G)*t),
				B: uint8(float64(c1.B)*(1-t) + float64(c2.B)*t),
				A: 0xFF,
			})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func writeZipJSON(zw *zip.Writer, name string, v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	writeZipBytes(zw, name, b)
}

func writeZipBytes(zw *zip.Writer, name string, b []byte) {
	if f, err := zw.Create(name); err == nil {
		_, _ = f.Write(b)
	}
}
