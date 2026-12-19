// Package safety handles Bedrock Safety, Chat signing, Messages, and Telemetry
// endpoints (safety-secondary.franchise.minecraft-services.net,
// chat.franchise.minecraft-services.net, signals.minecraft.net).
package safety

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// ServeHTTP answers safety, chat, messaging, and telemetry endpoints cleanly.
func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.ToLower(strings.TrimRight(r.URL.Path, "/"))
	switch {
	case path == "/ingest":
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 256<<10))
		w.WriteHeader(http.StatusNoContent)
	case path == "/api/v1.0/config/client-metadata":
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"banReasons":    []any{},
				"reportReasons": []any{},
				"reportAreas":   []any{},
				"translations":  map[string]any{},
			},
		})
	case path == "/api/v1.0/scan/text/client":
		var in struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in)
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"filteredText": in.Text,
				"isBlocked":    false,
			},
		})
	case path == "/api/v1.0/scan/image" || path == "/api/v1.0/scan/skin":
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 2<<20))
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"isBlocked": false, "verdict": "Allowed"}})
	case strings.HasPrefix(path, "/api/v1.0/blockedserver/"):
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"isBlocked": false}})
	case path == "/api/v1.0/report/counter":
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"remainingReports": 10}})
	case path == "/api/v1.0/report" || path == "/api/v1.0/report/minecraftauth":
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 64<<10))
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"accepted": true}})
	case path == "/api/v1.0/chat/sign":
		body, _ := io.ReadAll(io.LimitReader(r.Body, 32<<10))
		sum := sha256.Sum256(body)
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"signature": base64.StdEncoding.EncodeToString(sum[:]),
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			},
		})
	case path == "/api/v1.0/chat/broadcast":
		_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 32<<10))
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"sent": true}})
	case strings.HasPrefix(path, "/api/v1.0/messages/"):
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"messages": []any{}}})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{}})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	b = append(b, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
