// Package discovery serves Minecraft Bedrock's endpoint discovery API
// (client.discovery.minecraft-services.net) matching Switch v1.26.71+.
package discovery

import (
	"encoding/json"
	"net/http"
	"strings"
)

// Config configures the service URIs advertised to Bedrock clients.
type Config struct {
	PlayFabTitleID string
	STUNURI        string
	TURNURI        string
	BaseDomain     string // default "minecraft-services.net"
}

// Handler serves /api/v1.0/discovery* and /api/v2.0/discovery/blob/client.
type Handler struct {
	Cfg Config
}

func (h *Handler) domain() string {
	if d := strings.TrimSpace(h.Cfg.BaseDomain); d != "" {
		return d
	}
	return "minecraft-services.net"
}

func (h *Handler) titleID() string {
	if t := strings.TrimSpace(h.Cfg.PlayFabTitleID); t != "" {
		return t
	}
	return "20CA2"
}

func (h *Handler) stunURI() string {
	if s := strings.TrimSpace(h.Cfg.STUNURI); s != "" {
		return s
	}
	return "stun:openpak.org:3478"
}

func (h *Handler) turnURI() string {
	if s := strings.TrimSpace(h.Cfg.TURNURI); s != "" {
		return s
	}
	return "turn:openpak.org:3478"
}

// Environments returns the Bedrock serviceEnvironments map matching v1.26.71.
func (h *Handler) Environments() map[string]any {
	return h.EnvironmentsForTitle(h.titleID())
}

// EnvironmentsForTitle returns the serviceEnvironments map for a specific PlayFab TitleID
// (e.g., "20CA2" for Minecraft Bedrock, "1401D" for Minecraft Legends).
func (h *Handler) EnvironmentsForTitle(tid string) map[string]any {
	d := h.domain()
	if strings.TrimSpace(tid) == "" {
		tid = h.titleID()
	}
	return map[string]any{
		"persona": map[string]any{
			"prod": map[string]any{
				"serviceUri":     "https://persona-secondary.franchise." + d,
				"playfabTitleId": tid,
			},
		},
		"store": map[string]any{
			"prod": map[string]any{
				"serviceUri":        "https://store.mktpl." + d,
				"playfabTitleId":    tid,
				"eduPlayFabTitleId": "6955F",
			},
		},
		"auth": map[string]any{
			"prod": map[string]any{
				"serviceUri":        "https://authorization.franchise." + d,
				"issuer":            "https://authorization.franchise." + d,
				"playfabTitleId":    tid,
				"eduPlayFabTitleId": "6955F",
			},
		},
		"signaling": map[string]any{
			"prod": map[string]any{
				"serviceUri": "wss://signaling-tm-northeurope.franchise." + d,
				"stunUri":    h.stunURI(),
				"turnUri":    h.turnURI(),
			},
		},
		"filetocloud": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://client.support-files." + d,
			},
		},
		"safety": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://safety-secondary.franchise." + d,
			},
		},
		"mpsas": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://secondary.allocation.multiplayer." + d,
			},
		},
		"gatherings": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://gatherings-secondary.franchise." + d,
			},
		},
		"messaging": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://messaging.mktpl." + d,
			},
		},
		"entitlements": map[string]any{
			"prod": map[string]any{
				"serviceUri":     "https://entitlements.mktpl." + d,
				"playfabTitleId": tid,
			},
		},
		"realmspayments": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://payments.realms." + d,
			},
		},
		"frontend": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://client.allocation.multiplayer." + d,
			},
		},
		"multiplayer": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://secondary.multiplayer." + d,
			},
		},
		"cdn": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://cdn.gatherings.franchise." + d + "/public/",
			},
		},
		"realmsfrontend": map[string]any{
			"prod": map[string]any{
				"serviceUri":     "https://frontend.realms." + d,
				"playfabTitleId": tid,
			},
		},
		"net": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://net-secondary.web." + d,
			},
		},
		"chat": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://chat.franchise." + d,
			},
		},
		"legacyrealms-frontend": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://bedrock.frontendlegacy.realms." + d + "/",
			},
		},
		"legacyrealms-payments": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://paymentslegacy.realms." + d,
			},
		},
		"realms_frontend_bedrock_legacy": map[string]any{
			"prod": map[string]any{
				"serviceUri": "https://bedrock.frontendlegacy.realms." + d,
			},
		},
		"client_features": map[string]any{
			"prod": map[string]any{
				"nsaLinkingU6":               "true",
				"signInHeroMessage":          "1",
				"nsaLinkingControlRolloutU6": "100",
				"nsaLinkingControlRolloutU7": "100",
			},
		},
	}
}

// ServeHTTP answers all Bedrock Discovery endpoints.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	build := "1.26.71"
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	for i := 0; i < len(parts)-1; i++ {
		if strings.EqualFold(parts[i], "builds") && parts[i+1] != "" {
			build = parts[i+1]
		}
	}
	if b := strings.TrimSpace(r.URL.Query().Get("buildNumber")); b != "" {
		build = b
	}
	tid := h.titleID()
	if strings.HasPrefix(build, "1.18.") {
		// Minecraft Legends (Switch v1.18.19068.0) queries MinecraftPE/builds/1.18.19068
		// and authenticates against PlayFab title 1401D.
		tid = "1401D"
	}
	envs := h.EnvironmentsForTitle(tid)
	// Single-service lookup: /api/v1.0/discovery/{serviceName}
	if len(parts) == 4 && strings.EqualFold(parts[2], "discovery") {
		if svc, ok := envs[strings.ToLower(parts[3])]; ok {
			writeJSON(w, http.StatusOK, map[string]any{"result": svc})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"serviceEnvironments": envs,
			"supportedEnvironments": map[string]any{
				build: []string{"prod"},
			},
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	b = append(b, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
