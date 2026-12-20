// Package cosmetics serves Minecraft Bedrock's Dressing Room, Persona,
// Entitlements, Store Layout, Virtual Currency, Inventory, Transactions, and
// CDN asset delivery — backed by OpenPak Rewards and 100% original OpenPak
// community cosmetics (Capes + Explorers Skin Pack).
package cosmetics

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-bedrock/internal/auth"
)

// Item defines one original OpenPak Bedrock cosmetic available in OpenPak Rewards.
type Item struct {
	ID          string
	GameRef     string
	Slot        string // persona_capes | skin_pack
	Name        string
	Description string
	Price       int
	Rarity      string
	Primary     color.RGBA
	Accent      color.RGBA
	Trim        color.RGBA
	AssetExt    string // png | zip | mcpack | mctemplate | mcaddon
	SeasonStart string // optional recurring MM-DD UTC window start (e.g. "12-01")
	SeasonEnd   string // optional recurring MM-DD UTC window end   (e.g. "02-28")
}

// InSeason reports whether t (UTC) falls inside the item's recurring seasonal window.
// Year-round items (empty SeasonStart/SeasonEnd) are always in season.
func (it Item) InSeason(t time.Time) bool {
	if it.SeasonStart == "" || it.SeasonEnd == "" {
		return true
	}
	md := t.UTC().Format("01-02")
	if it.SeasonStart <= it.SeasonEnd {
		return md >= it.SeasonStart && md <= it.SeasonEnd
	}
	return md >= it.SeasonStart || md <= it.SeasonEnd
}

// Catalog is the canonical set of original OpenPak Minecraft Bedrock cosmetics.
var Catalog = []Item{
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000001",
		GameRef:     "openpak-cape-founder",
		Slot:        "persona_capes",
		Name:        "OpenPak Founder Cape",
		Description: "Teal and gold compass cape celebrating early OpenPak explorers.",
		Price:       50,
		Rarity:      "rare",
		Primary:     color.RGBA{0x0F, 0x6E, 0x7A, 0xFF},
		Accent:      color.RGBA{0xF5, 0xC4, 0x3A, 0xFF},
		Trim:        color.RGBA{0x09, 0x3D, 0x45, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000002",
		GameRef:     "openpak-cape-aurora",
		Slot:        "persona_capes",
		Name:        "OpenPak Aurora Cape",
		Description: "Shifting northern-lights emerald and violet cape.",
		Price:       75,
		Rarity:      "rare",
		Primary:     color.RGBA{0x18, 0x26, 0x4E, 0xFF},
		Accent:      color.RGBA{0x35, 0xE2, 0xA8, 0xFF},
		Trim:        color.RGBA{0x8E, 0x54, 0xE9, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000003",
		GameRef:     "openpak-cape-obsidian",
		Slot:        "persona_capes",
		Name:        "Obsidian Portal Cape",
		Description: "Deep obsidian weave with glowing amethyst portal runes.",
		Price:       100,
		Rarity:      "epic",
		Primary:     color.RGBA{0x1A, 0x10, 0x29, 0xFF},
		Accent:      color.RGBA{0xB0, 0x42, 0xFF, 0xFF},
		Trim:        color.RGBA{0x47, 0x1E, 0x6B, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000004",
		GameRef:     "openpak-cape-emerald",
		Slot:        "persona_capes",
		Name:        "Emerald Navigator Cape",
		Description: "Pixel emerald crest cape for seasoned builders.",
		Price:       100,
		Rarity:      "epic",
		Primary:     color.RGBA{0x0D, 0x4F, 0x2B, 0xFF},
		Accent:      color.RGBA{0x34, 0xE8, 0x7A, 0xFF},
		Trim:        color.RGBA{0xD7, 0xFF, 0xE2, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000005",
		GameRef:     "openpak-cape-champion",
		Slot:        "persona_capes",
		Name:        "OpenPak Champion Cape",
		Description: "Royal crimson banner woven with a golden crown crest.",
		Price:       200,
		Rarity:      "legendary",
		Primary:     color.RGBA{0x7C, 0x13, 0x24, 0xFF},
		Accent:      color.RGBA{0xFF, 0xD2, 0x3F, 0xFF},
		Trim:        color.RGBA{0x45, 0x08, 0x12, 0xFF},
		AssetExt:    "png",
	},
	{
		ID:          "8e4a1f01-4c2b-4d9a-9001-000000000006",
		GameRef:     "openpak-skinpack-explorers",
		Slot:        "skin_pack",
		Name:        "OpenPak Explorers Skin Pack",
		Description: "Four original OpenPak explorer skins: Navigator, Redstone Engineer, Skyfarer, and Deep Miner.",
		Price:       150,
		Rarity:      "epic",
		Primary:     color.RGBA{0x1D, 0x5B, 0x8C, 0xFF},
		Accent:      color.RGBA{0xF2, 0xA9, 0x3B, 0xFF},
		Trim:        color.RGBA{0x10, 0x32, 0x4D, 0xFF},
		AssetExt:    "zip",
	},
}

// Handler serves Bedrock entitlements, persona, store layout, and CDN assets.
type Handler struct {
	Auth       *auth.Service
	Wallet     *emit.Wallet // nil when Rewards wallet is disabled
	CDNBaseURL string       // e.g. https://cdn.gatherings.franchise.minecraft-services.net/public/openpak
	Now        func() time.Time

	once     sync.Once
	assets   map[string][]byte
	previews map[string][]byte
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now().UTC()
	}
	return time.Now().UTC()
}

func (h *Handler) cdnBase() string {
	if b := strings.TrimRight(strings.TrimSpace(h.CDNBaseURL), "/"); b != "" {
		return b
	}
	return "https://cdn.gatherings.franchise.minecraft-services.net/public/openpak"
}

func (h *Handler) ensureAssets() {
	h.once.Do(func() {
		h.assets = make(map[string][]byte, len(Catalog))
		h.previews = make(map[string][]byte, len(Catalog))
		for _, it := range Catalog {
			h.assets[it.GameRef+"."+it.AssetExt] = BuildAsset(it)
			h.previews[it.GameRef+"-preview.png"] = RenderItemPreviewPNG(it)
		}
	})
}

// ServeCDN serves /public/openpak/{file} (cape PNGs, previews, skin packs, persona bundles, mcpack/mctemplate/mcaddon).
func (h *Handler) ServeCDN(w http.ResponseWriter, r *http.Request) {
	h.ensureAssets()
	name := strings.TrimPrefix(r.URL.Path, "/public/openpak/")
	if b, ok := h.assets[name]; ok {
		ct := "application/zip"
		if strings.HasSuffix(name, ".png") {
			ct = "image/png"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return
	}
	if b, ok := h.previews[name]; ok {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return
	}
	http.NotFound(w, r)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/public/openpak/") {
		h.ServeCDN(w, r)
		return
	}
	id, err := h.Auth.Authenticate(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	path := strings.ToLower(strings.TrimRight(r.URL.Path, "/"))
	switch {
	case path == "/api/v1.0/currencies/virtual/balances":
		h.balances(w, r, id)
	case path == "/api/v1.0/player/inventory" || path == "/api/v1.0/inventory/refresh":
		h.inventory(w, r, id)
	case path == "/api/v1.0/transaction/virtual" || path == "/api/v1.0/transaction/prepare-redeem" || path == "/api/v1.0/transaction/confirm-redeem" || path == "/api/v1.0/transaction/redeem":
		h.purchase(w, r, id)
	case path == "/api/persona/items":
		h.personaItems(w, r, id)
	case path == "/api/v1.0/session/config" || path == "/api/v1.0/configuration":
		h.sessionConfig(w)
	case strings.HasPrefix(path, "/api/v1.0/layout/") || strings.HasPrefix(path, "/api/v2.0/layout/") || strings.HasPrefix(path, "/api/v1.0/search/"):
		h.layout(w, r, id)
	case path == "/api/v1.0/subscriptions/client/state":
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"subscriptions": []any{}}})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{}})
	}
}

func (h *Handler) walletSubject(id *auth.Identity) string {
	if id.BaasUserID != "" {
		return id.BaasUserID
	}
	return id.AccountID
}

func (h *Handler) balances(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	var bal int64
	if h.Wallet != nil && h.Wallet.URL != "" && h.Wallet.Key != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		if snap, err := h.Wallet.InventoryFor(ctx, h.walletSubject(id), ""); err == nil && snap.Account != "" && !snap.Frozen {
			bal = snap.Balance
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"balances": []map[string]any{{
				"currencyId": "openpak_points",
				"code":       "MC",
				"amount":     bal,
			}},
		},
	})
}

func (h *Handler) ownedSet(ctx context.Context, id *auth.Identity) (map[string]bool, int64) {
	owned := map[string]bool{}
	var bal int64
	if h.Wallet == nil || h.Wallet.URL == "" || h.Wallet.Key == "" {
		return owned, 0
	}
	qctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	snap, err := h.Wallet.InventoryFor(qctx, h.walletSubject(id), "")
	if err != nil || snap.Account == "" || snap.Frozen {
		return owned, 0
	}
	bal = snap.Balance
	for _, list := range [][]emit.Ref{snap.Base, snap.Owned} {
		for _, ref := range list {
			if ref.GameRef != "" {
				owned[ref.GameRef] = true
			}
		}
	}
	return owned, bal
}

func (h *Handler) inventory(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	owned, _ := h.ownedSet(r.Context(), id)
	base := h.cdnBase()
	items := make([]map[string]any, 0, len(owned))
	for _, it := range Catalog {
		if !owned[it.GameRef] {
			continue
		}
		items = append(items, map[string]any{
			"id":            it.ID,
			"friendlyId":    it.GameRef,
			"type":          it.Slot,
			"displayName":   it.Name,
			"description":   it.Description,
			"rarity":        it.Rarity,
			"downloadUrl":   fmt.Sprintf("%s/%s.%s", base, it.GameRef, it.AssetExt),
			"thumbnailUrl":  fmt.Sprintf("%s/%s-preview.png", base, it.GameRef),
			"isOwned":       true,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"items": items,
			"count": len(items),
		},
	})
}

func (h *Handler) personaItems(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	owned, _ := h.ownedSet(r.Context(), id)
	base := h.cdnBase()
	now := h.now()
	items := make([]map[string]any, 0, len(Catalog))
	for _, it := range Catalog {
		if !owned[it.GameRef] && !it.InSeason(now) {
			continue
		}
		items = append(items, map[string]any{
			"id":           it.ID,
			"pieceId":      it.ID,
			"friendlyId":   it.GameRef,
			"pieceType":    it.Slot,
			"title":        it.Name,
			"description":  it.Description,
			"rarity":       it.Rarity,
			"price":        it.Price,
			"currency":     "MC",
			"owned":        owned[it.GameRef],
			"downloadUrl":  fmt.Sprintf("%s/%s.%s", base, it.GameRef, it.AssetExt),
			"thumbnailUrl": fmt.Sprintf("%s/%s-preview.png", base, it.GameRef),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"items": items}})
}

func (h *Handler) layout(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	owned, bal := h.ownedSet(r.Context(), id)
	base := h.cdnBase()
	now := h.now()
	offers := make([]map[string]any, 0, len(Catalog))
	for _, it := range Catalog {
		if !owned[it.GameRef] && !it.InSeason(now) {
			continue
		}
		offers = append(offers, map[string]any{
			"id":           it.ID,
			"productId":    it.GameRef,
			"type":         it.Slot,
			"title":        it.Name,
			"description":  it.Description,
			"price":        it.Price,
			"currency":     "MC",
			"isOwned":      owned[it.GameRef],
			"thumbnailUrl": fmt.Sprintf("%s/%s-preview.png", base, it.GameRef),
			"downloadUrl":  fmt.Sprintf("%s/%s.%s", base, it.GameRef, it.AssetExt),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"pageId":  "openpak_rewards_dressing_room",
			"balance": bal,
			"items":   offers,
		},
	})
}

func (h *Handler) purchase(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	if h.Wallet == nil || h.Wallet.URL == "" || h.Wallet.Key == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "rewards_disabled"})
		return
	}
	var in struct {
		ItemID    string `json:"itemId"`
		ProductID string `json:"productId"`
		Price     *int   `json:"price"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_json"})
		return
	}
	ref := strings.TrimSpace(in.ProductID)
	if ref == "" {
		ref = strings.TrimSpace(in.ItemID)
	}
	var target *Item
	for i := range Catalog {
		if strings.EqualFold(Catalog[i].GameRef, ref) || strings.EqualFold(Catalog[i].ID, ref) {
			target = &Catalog[i]
			break
		}
	}
	if target == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "item_not_found"})
		return
	}
	if !target.InSeason(h.now()) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "out_of_season"})
		return
	}
	price := target.Price
	if in.Price != nil && *in.Price != target.Price {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "price_mismatch"})
		return
	}
	sum := sha256.Sum256([]byte(id.AccountID + "\x00" + target.GameRef))
	transID := fmt.Sprintf("mc_%x", sum[:16])
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, err := h.Wallet.Buy(ctx, h.walletSubject(id), target.GameRef, transID, price); err != nil {
		var refusal *emit.Refusal
		if errors.As(err, &refusal) {
			if refusal.Code == "owned" || refusal.Code == "already_owned" {
				writeJSON(w, http.StatusOK, map[string]any{
					"result": map[string]any{"transactionId": transID, "itemId": target.ID, "productId": target.GameRef, "status": "Owned"},
				})
				return
			}
			status := refusal.Status
			if status < 400 || status >= 600 {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]any{"error": refusal.Code})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "rewards_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"transactionId": transID,
			"itemId":        target.ID,
			"productId":     target.GameRef,
			"pricePaid":     price,
			"status":        "Succeeded",
		},
	})
}

func (h *Handler) sessionConfig(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"currencyCode":           "MC",
			"playfabCommerceEnabled": true,
			"openpakRewardsShop":     true,
		},
	})
}

// RenderCapePNG generates a clean 64x32 Minecraft Bedrock cape texture PNG with
// a geometric border and diamond/compass emblem using primary, accent, and trim colors.
func RenderCapePNG(primary, accent, trim color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	// Standard Bedrock cape front UV is x=[1..10], y=[1..16]; back UV x=[12..21], y=[1..16].
	fillRect := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	fillRect(0, 0, 21, 16, trim)
	fillRect(1, 1, 10, 16, primary)
	fillRect(12, 1, 21, 16, primary)
	// Border trim on front & back faces.
	for x := 1; x <= 10; x++ {
		img.SetRGBA(x, 1, trim)
		img.SetRGBA(x, 16, trim)
	}
	for y := 1; y <= 16; y++ {
		img.SetRGBA(1, y, trim)
		img.SetRGBA(10, y, trim)
	}
	// Geometric compass diamond on cape front (centered around x=5..6, y=8..9).
	for dy := -3; dy <= 3; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if abs(dx)+abs(dy) <= 3 {
				img.SetRGBA(5+dx, 8+dy, accent)
				img.SetRGBA(6+dx, 8+dy, accent)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// RenderPreviewPNG generates a crisp 128x128 preview thumbnail for the Rewards shop UI.
func RenderPreviewPNG(primary, accent, trim color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	// Subtle dark backdrop.
	bg := color.RGBA{0x12, 0x16, 0x1E, 0xFF}
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			img.SetRGBA(x, y, bg)
		}
	}
	// Draw scaled cape silhouette centered (x=34..93, y=14..113).
	for y := 14; y < 114; y++ {
		for x := 34; x < 94; x++ {
			c := primary
			if x < 40 || x >= 88 || y < 20 || y >= 108 {
				c = trim
			} else if abs(x-64)+abs(y-60) <= 18 {
				c = accent
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// BuildExplorersSkinPackZip creates a valid Bedrock skin pack ZIP archive with
// 4 original 64x64 pixel-art skins, manifest.json, and skins.json.
func BuildExplorersSkinPackZip(it Item) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	type skinDef struct {
		name string
		file string
		body color.RGBA
		trim color.RGBA
	}
	skins := []skinDef{
		{"OpenPak Navigator", "navigator.png", color.RGBA{0x0F, 0x6E, 0x7A, 0xFF}, color.RGBA{0xF5, 0xC4, 0x3A, 0xFF}},
		{"Redstone Engineer", "engineer.png", color.RGBA{0x9E, 0x1B, 0x24, 0xFF}, color.RGBA{0xE8, 0xD6, 0xB3, 0xFF}},
		{"OpenPak Skyfarer", "skyfarer.png", color.RGBA{0x2D, 0x4E, 0x8C, 0xFF}, color.RGBA{0x5A, 0xE2, 0xFF, 0xFF}},
		{"Deep Slate Miner", "miner.png", color.RGBA{0x38, 0x3E, 0x4C, 0xFF}, color.RGBA{0x44, 0xD9, 0x82, 0xFF}},
	}

	manifest := map[string]any{
		"format_version": 1,
		"header": map[string]any{
			"name":    it.Name,
			"uuid":    it.ID,
			"version": []int{1, 0, 0},
		},
		"modules": []map[string]any{{
			"type":    "skin_pack",
			"uuid":    "8e4a1f01-4c2b-4d9a-9002-000000000006",
			"version": []int{1, 0, 0},
		}},
	}
	mb, _ := json.MarshalIndent(manifest, "", "  ")
	if f, err := zw.Create("manifest.json"); err == nil {
		_, _ = f.Write(mb)
	}

	skinEntries := make([]map[string]any, 0, len(skins))
	for _, sk := range skins {
		skinEntries = append(skinEntries, map[string]any{
			"localization_name": sk.name,
			"geometry":          "geometry.humanoid.custom",
			"texture":           sk.file,
			"type":              "free",
		})
		if f, err := zw.Create(sk.file); err == nil {
			_, _ = f.Write(renderSimpleSkinPNG(sk.body, sk.trim))
		}
	}
	skinsDoc := map[string]any{
		"serialize_name":    "OpenPakExplorers",
		"localization_name": "OpenPakExplorers",
		"skins":             skinEntries,
	}
	sb, _ := json.MarshalIndent(skinsDoc, "", "  ")
	if f, err := zw.Create("skins.json"); err == nil {
		_, _ = f.Write(sb)
	}
	_ = zw.Close()
	return buf.Bytes()
}

func renderSimpleSkinPNG(body, trim color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	skin := color.RGBA{0xE0, 0xB4, 0x8E, 0xFF}
	fill := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	// Head UV (0..32, 0..16), Body/Limbs UV (0..64, 16..48).
	fill(0, 0, 32, 16, skin)
	fill(8, 8, 16, 10, trim) // visor/headband
	fill(0, 16, 64, 48, body)
	fill(20, 24, 28, 28, trim) // chest emblem
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	b = append(b, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
