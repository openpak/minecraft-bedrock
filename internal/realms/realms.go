// Package realms serves Minecraft Bedrock's Realms frontend
// (frontend.realms.minecraft-services.net, bedrock.frontend*.realms.minecraft-services.net,
// pocket.realms.minecraft.net), Realms Payments, and Gatherings / Featured
// Community Servers (gatherings*.franchise.minecraft-services.net).
package realms

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-bedrock/internal/auth"
	"github.com/openpak/minecraft-bedrock/internal/store"
)

// FeaturedServer is one OpenPak-hosted community Bedrock dedicated server.
type FeaturedServer struct {
	ID          string `json:"experienceId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
}

// Handler serves Realms and Gatherings/Featured Servers endpoints.
type Handler struct {
	Auth            *auth.Service
	Store           *store.Store
	Rewards         *emit.Client
	CommunityHost   string // optional BEDROCK_REALM_HOST (e.g. mc.openpak.org)
	CommunityPort   int    // default 19132
	FeaturedServers []FeaturedServer
}

func (h *Handler) communityPort() int {
	if h.CommunityPort > 0 {
		return h.CommunityPort
	}
	return 19132
}

// ServeRealms answers Realms frontend & payments requests.
func (h *Handler) ServeRealms(w http.ResponseWriter, r *http.Request) {
	path := strings.ToLower(strings.TrimRight(r.URL.Path, "/"))
	// Version compatibility check is often unauthenticated.
	if path == "/mco/client/compatible" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("COMPATIBLE"))
		return
	}
	id, err := h.Auth.Authenticate(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	switch {
	case path == "/worlds" && r.Method == http.MethodGet:
		h.listWorlds(w, r, id)
	case path == "/worlds" && r.Method == http.MethodPost:
		h.createWorld(w, r, id)
	case strings.HasPrefix(path, "/worlds/") && strings.HasSuffix(path, "/join/pc"):
		h.joinWorld(w, r, id, path)
	case strings.HasPrefix(path, "/worlds/") && r.Method == http.MethodGet:
		h.listWorlds(w, r, id)
	case path == "/invites/count/pending":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("0"))
	case path == "/invites/pending" || path == "/invites/all":
		writeJSON(w, http.StatusOK, map[string]any{"invites": []any{}})
	case path == "/activities/liveplayerlist":
		writeJSON(w, http.StatusOK, map[string]any{"lists": []any{}})
	case path == "/subscriptions/client/state" || path == "/api/v1.0/subscriptions/client/state":
		writeJSON(w, http.StatusOK, map[string]any{"subscriptions": []any{}, "active": true})
	case strings.HasPrefix(path, "/stories"):
		h.stories(w, r, id)
	case path == "/mco/available":
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("true"))
	case path == "/notifications":
		writeJSON(w, http.StatusOK, map[string]any{"notifications": []any{}})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (h *Handler) listWorlds(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	rows, _ := h.Store.ListRealms(r.Context())
	servers := make([]map[string]any, 0, len(rows)+1)
	if strings.TrimSpace(h.CommunityHost) != "" {
		servers = append(servers, map[string]any{
			"id":          1,
			"owner":       "OpenPak",
			"ownerUUID":   "0",
			"name":        "OpenPak Community Realm",
			"motd":        "Welcome to OpenPak Bedrock",
			"state":       "OPEN",
			"maxPlayers":  40,
			"worldType":   "NORMAL",
			"expired":     false,
			"daysLeft":    999,
			"clubId":      1,
			"minigameName": nil,
		})
	}
	for _, rm := range rows {
		servers = append(servers, map[string]any{
			"id":         rm.ID,
			"owner":      id.DisplayName,
			"ownerUUID":  rm.OwnerXUID,
			"name":       rm.Name,
			"motd":       rm.MOTD,
			"state":      rm.State,
			"maxPlayers": rm.MaxPlayers,
			"worldType":  "NORMAL",
			"expired":    false,
			"daysLeft":   999,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": servers})
}

func (h *Handler) createWorld(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	var in struct {
		Name       string `json:"name"`
		MOTD       string `json:"motd"`
		MaxPlayers int    `json:"maxPlayers"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in)
	if strings.TrimSpace(in.Name) == "" {
		in.Name = id.DisplayName + "'s Realm"
	}
	rm, err := h.Store.CreateRealm(r.Context(), store.Realm{
		OwnerAccountID: id.AccountID,
		OwnerXUID:      id.XUID,
		Name:           in.Name,
		MOTD:           in.MOTD,
		MaxPlayers:     in.MaxPlayers,
		HostAddr:       h.CommunityHost,
		HostPort:       h.communityPort(),
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "store_failed"})
		return
	}
	writeJSON(w, http.StatusOK, rm)
}

func (h *Handler) joinWorld(w http.ResponseWriter, r *http.Request, id *auth.Identity, path string) {
	host := strings.TrimSpace(h.CommunityHost)
	port := h.communityPort()
	if host == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "no_realm_server_configured"})
		return
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	if h.Rewards != nil && h.Rewards.Enabled() {
		day := time.Now().UTC().Format("2006-01-02")
		h.Rewards.Event(emit.Event{
			ID:      fmt.Sprintf("minecraft_featured_server_joins:realm:%s:%s", id.AccountID, day),
			Metric:  "minecraft_featured_server_joins",
			Account: id.AccountID,
			Keys:    []string{"realm:" + day},
			At:      time.Now().UTC(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"address":           addr,
		"networkProtocol":   "DEFAULT",
		"pendingUpdate":     false,
		"resourcePackUrl":   "",
		"resourcePackHash":  "",
	})
}

func (h *Handler) stories(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	realmID, _ := strconv.ParseInt(r.URL.Query().Get("realmId"), 10, 64)
	if realmID <= 0 {
		realmID = 1
	}
	if r.Method == http.MethodPost {
		var in struct {
			Body string `json:"body"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
		if strings.TrimSpace(in.Body) != "" {
			st := store.RealmStory{
				ID:        fmt.Sprintf("story-%d", time.Now().UnixNano()),
				RealmID:   realmID,
				AccountID: id.AccountID,
				XUID:      id.XUID,
				Body:      strings.TrimSpace(in.Body),
				CreatedAt: time.Now().UTC(),
			}
			_ = h.Store.AddStory(r.Context(), st)
			writeJSON(w, http.StatusOK, st)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	list, _ := h.Store.ListStories(r.Context(), realmID)
	writeJSON(w, http.StatusOK, map[string]any{"result": list})
}

// ServeGatherings answers Gatherings & Featured Community Servers requests.
func (h *Handler) ServeGatherings(w http.ResponseWriter, r *http.Request) {
	path := strings.ToLower(strings.TrimRight(r.URL.Path, "/"))
	switch path {
	case "/api/v2.0/dataquery/playercounts":
		counts := make([]map[string]any, 0, len(h.FeaturedServers))
		for _, srv := range h.FeaturedServers {
			counts = append(counts, map[string]any{
				"experienceId": srv.ID,
				"playerCount":  0,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"counts": counts}})
	case "/api/v2.0/join/eligibility":
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"eligible": true}})
	case "/api/v2.0/join", "/api/v2.0/join/experience", "/api/v2.0/join/scenario", "/api/v2.0/join/world/client":
		id, err := h.Auth.Authenticate(r)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		var in struct {
			ExperienceID string `json:"experienceId"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in)
		var target *FeaturedServer
		for i := range h.FeaturedServers {
			if strings.EqualFold(h.FeaturedServers[i].ID, in.ExperienceID) || target == nil {
				target = &h.FeaturedServers[i]
				if strings.EqualFold(h.FeaturedServers[i].ID, in.ExperienceID) {
					break
				}
			}
		}
		if target == nil && strings.TrimSpace(h.CommunityHost) != "" {
			target = &FeaturedServer{ID: "openpak-community", Name: "OpenPak Community Server", Host: h.CommunityHost, Port: h.communityPort()}
		}
		if target == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "no_featured_server"})
			return
		}
		if h.Rewards != nil && h.Rewards.Enabled() {
			day := time.Now().UTC().Format("2006-01-02")
			h.Rewards.Event(emit.Event{
				ID:      fmt.Sprintf("minecraft_featured_server_joins:%s:%s:%s", target.ID, id.AccountID, day),
				Metric:  "minecraft_featured_server_joins",
				Account: id.AccountID,
				Keys:    []string{target.ID + ":" + day},
				At:      time.Now().UTC(),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"experienceId": target.ID,
				"ipAddress":    target.Host,
				"port":         target.Port,
				"address":      fmt.Sprintf("%s:%d", target.Host, target.Port),
			},
		})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"experiences": h.FeaturedServers}})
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
