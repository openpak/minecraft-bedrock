package cosmetics

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
	"time"
)

func TestFullCatalogIntegrityAndAssets(t *testing.T) {
	if len(Catalog) != 47 {
		t.Fatalf("expected 47 catalog items, got %d", len(Catalog))
	}
	seenID := map[string]bool{}
	seenRef := map[string]bool{}
	slots := map[string]int{}

	for _, it := range Catalog {
		if seenID[it.ID] {
			t.Fatalf("duplicate ID %s", it.ID)
		}
		if seenRef[it.GameRef] {
			t.Fatalf("duplicate GameRef %s", it.GameRef)
		}
		seenID[it.ID] = true
		seenRef[it.GameRef] = true
		slots[it.Slot]++

		// Every preview must decode as a 128x128 PNG.
		prev := RenderItemPreviewPNG(it)
		pim, err := png.Decode(bytes.NewReader(prev))
		if err != nil || pim.Bounds().Dx() != 128 || pim.Bounds().Dy() != 128 {
			t.Fatalf("%s invalid preview PNG: err=%v bounds=%v", it.GameRef, err, pim.Bounds())
		}

		// Every downloadable asset must be a valid PNG (64x32 cape) or valid ZIP archive with manifest.json.
		asset := BuildAsset(it)
		if it.AssetExt == "png" {
			im, err := png.Decode(bytes.NewReader(asset))
			if err != nil || im.Bounds().Dx() != 64 || im.Bounds().Dy() != 32 {
				t.Fatalf("%s invalid cape PNG: err=%v bounds=%v", it.GameRef, err, im.Bounds())
			}
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(asset), int64(len(asset)))
		if err != nil {
			t.Fatalf("%s invalid zip (%s): %v", it.GameRef, it.AssetExt, err)
		}
		files := map[string]*zip.File{}
		for _, f := range zr.File {
			files[f.Name] = f
		}
		if files["manifest.json"] == nil {
			t.Fatalf("%s zip missing manifest.json", it.GameRef)
		}
		if it.Slot == "world_template" {
			lf := files["level.dat"]
			if lf == nil {
				t.Fatalf("%s mctemplate missing level.dat", it.GameRef)
			}
			rc, err := lf.Open()
			if err != nil {
				t.Fatalf("%s open level.dat: %v", it.GameRef, err)
			}
			var hdr [8]byte
			_, _ = rc.Read(hdr[:])
			_ = rc.Close()
			if ver := binary.LittleEndian.Uint32(hdr[:4]); ver != 10 {
				t.Fatalf("%s level.dat storageVersion=%d, want 10", it.GameRef, ver)
			}
		}
	}

	for _, wantSlot := range []string{
		"persona_capes", "skin_pack", "persona_head", "persona_hood",
		"persona_face_accessory", "persona_back", "persona_top", "persona_outerwear",
		"persona_bottom", "persona_feet", "persona_hand", "persona_emote",
		"resource_pack", "world_template", "addon",
	} {
		if slots[wantSlot] == 0 {
			t.Fatalf("missing required slot %s", wantSlot)
		}
	}
}

func TestSeasonalVisibilityWindows(t *testing.T) {
	byRef := map[string]Item{}
	for _, it := range Catalog {
		byRef[it.GameRef] = it
	}

	winter := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	jan := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	spring := time.Date(2027, 4, 15, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2027, 7, 15, 12, 0, 0, 0, time.UTC)
	autumn := time.Date(2027, 10, 15, 12, 0, 0, 0, time.UTC)

	// Year-round item always visible.
	for _, ts := range []time.Time{winter, jan, spring, summer, autumn} {
		if !byRef["openpak-cape-founder"].InSeason(ts) {
			t.Fatalf("founder cape should be year-round at %v", ts)
		}
	}

	// Winter items visible in Dec & Jan, hidden in Spring/Summer/Autumn.
	for _, ref := range []string{"openpak-cape-frost", "openpak-feet-frost-boots", "openpak-pack-winter-frost"} {
		if !byRef[ref].InSeason(winter) || !byRef[ref].InSeason(jan) {
			t.Fatalf("%s should be active in Winter", ref)
		}
		if byRef[ref].InSeason(spring) || byRef[ref].InSeason(summer) || byRef[ref].InSeason(autumn) {
			t.Fatalf("%s should be hidden outside Winter", ref)
		}
	}

	// Spring items visible only in Spring.
	for _, ref := range []string{"openpak-cape-cherry", "openpak-pack-spring-bloom"} {
		if !byRef[ref].InSeason(spring) || byRef[ref].InSeason(winter) || byRef[ref].InSeason(summer) || byRef[ref].InSeason(autumn) {
			t.Fatalf("%s wrong spring window", ref)
		}
	}

	// Summer items visible only in Summer.
	for _, ref := range []string{"openpak-cape-solstice", "openpak-head-explorer-hat", "openpak-addon-fireworks"} {
		if !byRef[ref].InSeason(summer) || byRef[ref].InSeason(winter) || byRef[ref].InSeason(spring) || byRef[ref].InSeason(autumn) {
			t.Fatalf("%s wrong summer window", ref)
		}
	}

	// Autumn items visible only in Autumn.
	for _, ref := range []string{"openpak-cape-autumn", "openpak-pack-cozy-autumn"} {
		if !byRef[ref].InSeason(autumn) || byRef[ref].InSeason(winter) || byRef[ref].InSeason(spring) || byRef[ref].InSeason(summer) {
			t.Fatalf("%s wrong autumn window", ref)
		}
	}
}
