// Package gallery implements Minecraft Bedrock's Screenshot Gallery API
// (/api/v1.0/gallery/*) with atomic disk storage, Postgres metadata, and
// OpenPak Rewards event emission (minecraft_gallery_uploads).
package gallery

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-bedrock/internal/auth"
	"github.com/openpak/minecraft-bedrock/internal/store"
)

const (
	maxScreenshotBytes = 8 << 20 // 8 MiB
	maxQuotaBytes      = 128 << 20
)

// Handler serves /api/v1.0/gallery/* endpoints.
type Handler struct {
	Auth       *auth.Service
	Store      *store.Store
	StorageDir string
	Rewards    *emit.Client
	PublicBase string // e.g. https://messaging.mktpl.minecraft-services.net
}

func (h *Handler) dir() string {
	if h.StorageDir == "" {
		return ""
	}
	return filepath.Join(h.StorageDir, "gallery")
}

func (h *Handler) filePath(id string) string {
	d := h.dir()
	if d == "" {
		return ""
	}
	safe := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return -1
	}, strings.ToLower(id))
	return filepath.Join(d, safe+".bin")
}

// DeleteBlob removes a screenshot blob from disk (used by Delete and account erasure).
func (h *Handler) DeleteBlob(id string) {
	if p := h.filePath(id); p != "" {
		_ = os.Remove(p)
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, err := h.Auth.Authenticate(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	path := strings.TrimRight(r.URL.Path, "/")
	low := strings.ToLower(path)

	switch {
	case low == "/api/v1.0/gallery" && r.Method == http.MethodGet:
		h.list(w, r, id.XUID, false)
	case low == "/api/v1.0/gallery" && r.Method == http.MethodPost:
		h.upload(w, r, id)
	case low == "/api/v1.0/gallery/featured" && r.Method == http.MethodGet:
		h.list(w, r, id.XUID, true)
	case strings.HasPrefix(low, "/api/v1.0/gallery/featured/xuid/") && r.Method == http.MethodGet:
		xuid := strings.TrimPrefix(path, "/api/v1.0/gallery/featured/xuid/")
		h.list(w, r, xuid, true)
	case strings.HasPrefix(low, "/api/v1.0/gallery/featured/"):
		itemID := strings.TrimPrefix(path, "/api/v1.0/gallery/featured/")
		h.setFeatured(w, r, id, itemID, r.Method != http.MethodDelete)
	case strings.HasPrefix(low, "/api/v1.0/gallery/size/xuid/") && r.Method == http.MethodGet:
		xuid := strings.TrimPrefix(path, "/api/v1.0/gallery/size/xuid/")
		h.size(w, r, xuid)
	case strings.HasPrefix(low, "/api/v1.0/gallery/xuid/") && r.Method == http.MethodGet:
		xuid := strings.TrimPrefix(path, "/api/v1.0/gallery/xuid/")
		h.list(w, r, xuid, false)
	case strings.HasPrefix(low, "/api/v1.0/gallery/"):
		itemID := strings.TrimPrefix(path, "/api/v1.0/gallery/")
		switch r.Method {
		case http.MethodGet:
			h.download(w, r, itemID)
		case http.MethodDelete:
			h.delete(w, r, id, itemID)
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		}
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, xuid string, featuredOnly bool) {
	items, err := h.Store.ListGallery(r.Context(), xuid, featuredOnly)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "store_failed"})
		return
	}
	base := strings.TrimRight(h.PublicBase, "/")
	if base == "" {
		base = "https://messaging.mktpl.minecraft-services.net"
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, map[string]any{
			"id":          it.ID,
			"xuid":        it.XUID,
			"title":       it.Title,
			"mimeType":    it.Mime,
			"sizeBytes":   it.SizeBytes,
			"isFeatured":  it.Featured,
			"captureTime": it.CreatedAt.Format(time.RFC3339),
			"imageUrl":    base + "/api/v1.0/gallery/" + it.ID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"screenshots": out, "count": len(out)}})
}

func (h *Handler) size(w http.ResponseWriter, r *http.Request, xuid string) {
	items, err := h.Store.ListGallery(r.Context(), xuid, false)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "store_failed"})
		return
	}
	var total int64
	for _, it := range items {
		total += it.SizeBytes
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"usedBytes":  total,
			"quotaBytes": maxQuotaBytes,
			"count":      len(items),
		},
	})
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxScreenshotBytes+1))
	if err != nil || len(raw) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "empty_body"})
		return
	}
	if len(raw) > maxScreenshotBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "too_large"})
		return
	}
	mime := r.Header.Get("Content-Type")
	if mime == "" {
		mime = "image/jpeg"
	}
	itemID := newUUID()
	if p := h.filePath(itemID); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "storage_error"})
			return
		}
		tmp := p + ".tmp"
		if err := os.WriteFile(tmp, raw, 0o600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "storage_error"})
			return
		}
		if err := os.Rename(tmp, p); err != nil {
			_ = os.Remove(tmp)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "storage_error"})
			return
		}
	}
	now := time.Now().UTC()
	it := store.GalleryItem{
		ID:        itemID,
		AccountID: id.AccountID,
		XUID:      id.XUID,
		Title:     strings.TrimSpace(r.Header.Get("X-Screenshot-Title")),
		Mime:      mime,
		SizeBytes: int64(len(raw)),
		CreatedAt: now,
	}
	if err := h.Store.PutGallery(r.Context(), it); err != nil {
		h.DeleteBlob(itemID)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "store_failed"})
		return
	}
	if h.Rewards != nil && h.Rewards.Enabled() {
		h.Rewards.Event(emit.Event{
			ID:      "minecraft_gallery_uploads:" + itemID,
			Metric:  "minecraft_gallery_uploads",
			Account: id.AccountID,
			Keys:    []string{itemID},
			At:      now,
		})
	}
	writeJSON(w, http.StatusCreated, map[string]any{"result": it})
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request, itemID string) {
	it, ok, err := h.Store.GetGallery(r.Context(), itemID)
	if err != nil || !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	p := h.filePath(itemID)
	if p == "" {
		writeJSON(w, http.StatusOK, map[string]any{"result": it})
		return
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "blob_missing"})
		return
	}
	w.Header().Set("Content-Type", it.Mime)
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request, id *auth.Identity, itemID string) {
	ok, err := h.Store.DeleteGallery(r.Context(), itemID, id.AccountID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "store_failed"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	h.DeleteBlob(itemID)
	writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"deleted": true}})
}

func (h *Handler) setFeatured(w http.ResponseWriter, r *http.Request, id *auth.Identity, itemID string, featured bool) {
	ok, err := h.Store.SetFeatured(r.Context(), itemID, id.AccountID, featured)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "store_failed"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"id": itemID, "isFeatured": featured}})
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	b = append(b, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
