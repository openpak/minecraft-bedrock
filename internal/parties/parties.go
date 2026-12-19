// Package parties implements Bedrock::Services::multiplayer Parties & Game
// Invites (secondary.multiplayer.minecraft-services.net):
//   - /api/v1.0/party/{create,findJoinable,{partyId},...}
//   - /api/v1.0/game/invite
package parties

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/openpak/minecraft-bedrock/internal/auth"
)

type Party struct {
	ID          string           `json:"id"`
	LeaderXUID  string           `json:"leaderId"`
	Privacy     string           `json:"privacy"`
	MaxMembers  int              `json:"maxMembers"`
	Members     []PartyMember    `json:"members"`
	Destination map[string]any   `json:"destination,omitempty"`
	UpdatedAt   time.Time        `json:"updatedAt"`
}

type PartyMember struct {
	XUID        string `json:"xuid"`
	PlayFabID   string `json:"playFabId,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Status      string `json:"status"`
}

type Invite struct {
	ID         string    `json:"inviteId"`
	PartyID    string    `json:"partyId,omitempty"`
	SenderXUID string    `json:"senderId"`
	TargetXUID string    `json:"targetId"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Handler serves Bedrock Parties and Game Invites in memory.
type Handler struct {
	Auth *auth.Service

	mu      sync.RWMutex
	parties map[string]*Party
	invites map[string]*Invite
}

func (h *Handler) init() {
	if h.parties == nil {
		h.parties = make(map[string]*Party)
	}
	if h.invites == nil {
		h.invites = make(map[string]*Invite)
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
	case low == "/api/v1.0/party/create" && r.Method == http.MethodPost:
		h.create(w, r, id)
	case low == "/api/v1.0/party/findjoinable":
		h.findJoinable(w, id)
	case low == "/api/v1.0/game/invite" && r.Method == http.MethodPost:
		h.gameInvite(w, r, id)
	case strings.HasPrefix(low, "/api/v1.0/party/"):
		h.partyOp(w, r, id, strings.TrimPrefix(path, "/api/v1.0/party/"))
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
	}
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	var in struct {
		Privacy    string `json:"privacy"`
		MaxMembers int    `json:"maxMembers"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in)
	if in.Privacy == "" {
		in.Privacy = "Open"
	}
	if in.MaxMembers <= 0 || in.MaxMembers > 40 {
		in.MaxMembers = 8
	}
	p := &Party{
		ID:         newUUID(),
		LeaderXUID: id.XUID,
		Privacy:    in.Privacy,
		MaxMembers: in.MaxMembers,
		Members: []PartyMember{{
			XUID:        id.XUID,
			PlayFabID:   id.PlayFabID,
			DisplayName: id.DisplayName,
			Status:      "Joined",
		}},
		UpdatedAt: time.Now().UTC(),
	}
	h.mu.Lock()
	h.init()
	h.parties[p.ID] = p
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"result": p})
}

func (h *Handler) findJoinable(w http.ResponseWriter, id *auth.Identity) {
	h.mu.RLock()
	out := []*Party{}
	for _, p := range h.parties {
		if !strings.EqualFold(p.Privacy, "Private") {
			out = append(out, p)
		}
	}
	h.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"parties": out}})
}

func (h *Handler) gameInvite(w http.ResponseWriter, r *http.Request, id *auth.Identity) {
	var in map[string]any
	_ = json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in)
	invID := newUUID()
	writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"inviteId": invID, "senderId": id.XUID}})
}

func (h *Handler) partyOp(w http.ResponseWriter, r *http.Request, id *auth.Identity, rest string) {
	parts := strings.Split(rest, "/")
	partyID := parts[0]
	if strings.EqualFold(partyID, "s2s") && len(parts) >= 2 {
		partyID = parts[1]
		parts = parts[1:]
	}
	sub := ""
	if len(parts) > 1 {
		sub = strings.ToLower(strings.Join(parts[1:], "/"))
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	h.init()
	p := h.parties[partyID]
	if p == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "party_not_found"})
		return
	}

	switch {
	case sub == "" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"result": p})
	case sub == "join":
		found := false
		for _, m := range p.Members {
			if m.XUID == id.XUID {
				found = true
				break
			}
		}
		if !found && len(p.Members) < p.MaxMembers {
			p.Members = append(p.Members, PartyMember{XUID: id.XUID, PlayFabID: id.PlayFabID, DisplayName: id.DisplayName, Status: "Joined"})
		}
		p.UpdatedAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, map[string]any{"result": p})
	case sub == "leave" || sub == "remove":
		target := id.XUID
		if sub == "remove" {
			var in struct {
				XUID string `json:"xuid"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
			if in.XUID != "" {
				target = in.XUID
			}
		}
		kept := p.Members[:0]
		for _, m := range p.Members {
			if m.XUID != target {
				kept = append(kept, m)
			}
		}
		p.Members = kept
		if len(p.Members) == 0 {
			delete(h.parties, partyID)
		} else if p.LeaderXUID == target {
			p.LeaderXUID = p.Members[0].XUID
		}
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"ok": true}})
	case sub == "update":
		var in struct {
			Privacy    string `json:"privacy"`
			MaxMembers int    `json:"maxMembers"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
		if in.Privacy != "" {
			p.Privacy = in.Privacy
		}
		if in.MaxMembers > 0 && in.MaxMembers <= 40 {
			p.MaxMembers = in.MaxMembers
		}
		p.UpdatedAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, map[string]any{"result": p})
	case sub == "setleader":
		var in struct {
			LeaderID string `json:"leaderId"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
		if in.LeaderID != "" {
			p.LeaderXUID = in.LeaderID
		}
		p.UpdatedAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, map[string]any{"result": p})
	case sub == "invite":
		var in struct {
			TargetID string `json:"targetId"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
		inv := &Invite{ID: newUUID(), PartyID: p.ID, SenderXUID: id.XUID, TargetXUID: in.TargetID, CreatedAt: time.Now().UTC()}
		h.invites[inv.ID] = inv
		writeJSON(w, http.StatusOK, map[string]any{"result": inv})
	case sub == "invite/accept":
		found := false
		for _, m := range p.Members {
			if m.XUID == id.XUID {
				found = true
				break
			}
		}
		if !found && len(p.Members) < p.MaxMembers {
			p.Members = append(p.Members, PartyMember{XUID: id.XUID, PlayFabID: id.PlayFabID, DisplayName: id.DisplayName, Status: "Joined"})
		}
		p.UpdatedAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, map[string]any{"result": p})
	case strings.HasPrefix(sub, "invite/"):
		writeJSON(w, http.StatusOK, map[string]any{"result": map[string]any{"partyId": p.ID, "leaderId": p.LeaderXUID}})
	case sub == "destination" && r.Method == http.MethodDelete:
		p.Destination = nil
		p.UpdatedAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, map[string]any{"result": p})
	case strings.HasPrefix(sub, "destination/"):
		var dest map[string]any
		_ = json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&dest)
		if dest == nil {
			dest = map[string]any{}
		}
		dest["type"] = strings.TrimPrefix(sub, "destination/")
		p.Destination = dest
		p.UpdatedAt = time.Now().UTC()
		writeJSON(w, http.StatusOK, map[string]any{"result": p})
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
	}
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
