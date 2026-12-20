// Command gen-rewards-catalog writes the OpenPak Rewards import manifest and
// 128x128 preview PNGs for every original OpenPak Minecraft Bedrock cosmetic
// and Minecraft profile badge/title.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"os"
	"path/filepath"

	"github.com/openpak/minecraft-bedrock/internal/cosmetics"
)

func main() {
	outDir := flag.String("out", ".", "directory to write catalog.json and previews/")
	flag.Parse()

	prevDir := filepath.Join(*outDir, "previews")
	if err := os.MkdirAll(prevDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}

	type importItem struct {
		ID          string   `json:"id"`
		Kind        string   `json:"kind"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Price       int      `json:"price"`
		Platforms   []string `json:"platforms"`
		GameID      string   `json:"game_id"`
		GameRef     string   `json:"game_ref"`
		GameSlot    string   `json:"game_slot"`
		Rarity      string   `json:"rarity"`
		Origin      string   `json:"origin"`
		Deliverable bool     `json:"deliverable"`
		SeasonStart string   `json:"season_start,omitempty"`
		SeasonEnd   string   `json:"season_end,omitempty"`
		Preview     string   `json:"preview"`
	}

	items := make([]importItem, 0, len(cosmetics.Catalog))
	for _, it := range cosmetics.Catalog {
		pngBytes := cosmetics.RenderItemPreviewPNG(it)
		prevPath := filepath.Join(prevDir, "minecraft-"+it.GameRef+".png")
		if err := os.WriteFile(prevPath, pngBytes, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write %s: %v\n", prevPath, err)
			os.Exit(1)
		}
		items = append(items, importItem{
			ID:          "minecraft-" + it.GameRef,
			Kind:        "game_cosmetic",
			Name:        it.Name,
			Description: it.Description,
			Price:       it.Price,
			Platforms:   []string{"switch"},
			GameID:      "minecraft",
			GameRef:     it.GameRef,
			GameSlot:    it.Slot,
			Rarity:      it.Rarity,
			Origin:      "openpak",
			Deliverable: true,
			SeasonStart: it.SeasonStart,
			SeasonEnd:   it.SeasonEnd,
			Preview:     "previews/minecraft-" + it.GameRef + ".png",
		})
	}

	// Also render 128x128 previews for Minecraft profile badges and titles.
	profileItems := []cosmetics.Item{
		{GameRef: "badge-minecraft-world-host", Slot: "world_template", Primary: color.RGBA{0x10, 0xB9, 0x81, 0xFF}, Accent: color.RGBA{0xFB, 0xBF, 0x24, 0xFF}, Trim: color.RGBA{0x06, 0x5F, 0x46, 0xFF}},
		{GameRef: "badge-minecraft-crafting-party", Slot: "persona_emote", Primary: color.RGBA{0x38, 0xBD, 0xF8, 0xFF}, Accent: color.RGBA{0xFD, 0xE0, 0x47, 0xFF}, Trim: color.RGBA{0x1E, 0x3A, 0x8A, 0xFF}},
		{GameRef: "badge-minecraft-photographer", Slot: "resource_pack", Primary: color.RGBA{0x8B, 0x5C, 0xF6, 0xFF}, Accent: color.RGBA{0xF0, 0xAB, 0xFC, 0xFF}, Trim: color.RGBA{0x4C, 0x1D, 0x95, 0xFF}},
		{GameRef: "badge-minecraft-veteran", Slot: "persona_head", Primary: color.RGBA{0xF5, 0x9E, 0x0B, 0xFF}, Accent: color.RGBA{0x34, 0xD3, 0x99, 0xFF}, Trim: color.RGBA{0x78, 0x35, 0x0F, 0xFF}},
		{GameRef: "title-minecraft-architect", Slot: "addon", Primary: color.RGBA{0x0D, 0x73, 0x77, 0xFF}, Accent: color.RGBA{0xF5, 0xC4, 0x3A, 0xFF}, Trim: color.RGBA{0x09, 0x3D, 0x45, 0xFF}},
		{GameRef: "title-minecraft-explorer", Slot: "persona_back", Primary: color.RGBA{0x0D, 0x2B, 0x36, 0xFF}, Accent: color.RGBA{0x28, 0xE7, 0xDE, 0xFF}, Trim: color.RGBA{0x1D, 0x5E, 0x6B, 0xFF}},
	}
	for _, pit := range profileItems {
		pngBytes := cosmetics.RenderItemPreviewPNG(pit)
		prevPath := filepath.Join(prevDir, pit.GameRef+".png")
		if err := os.WriteFile(prevPath, pngBytes, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write %s: %v\n", prevPath, err)
			os.Exit(1)
		}
	}

	b, err := json.MarshalIndent(map[string]any{"game": "minecraft", "items": items}, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal: %v\n", err)
		os.Exit(1)
	}
	manifestPath := filepath.Join(*outDir, "catalog.json")
	if err := os.WriteFile(manifestPath, append(b, '\n'), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", manifestPath, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %d in-game items + %d profile previews to %s\n", len(items), len(profileItems), *outDir)
}
