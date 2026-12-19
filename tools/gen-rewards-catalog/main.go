// Command gen-rewards-catalog writes the OpenPak Rewards import manifest and
// 128x128 preview PNGs for every original OpenPak Minecraft Bedrock cosmetic.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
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
		Origin      string   `json:"origin"`
		Deliverable bool     `json:"deliverable"`
		Preview     string   `json:"preview"`
	}

	items := make([]importItem, 0, len(cosmetics.Catalog))
	for _, it := range cosmetics.Catalog {
		pngBytes := cosmetics.RenderPreviewPNG(it.Primary, it.Accent, it.Trim)
		prevPath := filepath.Join(prevDir, it.GameRef+".png")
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
			Origin:      "openpak",
			Deliverable: true,
			Preview:     "previews/" + it.GameRef + ".png",
		})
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
	fmt.Printf("wrote %d items to %s and %s\n", len(items), manifestPath, prevDir)
}
