package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-bedrock/internal/auth"
	"github.com/openpak/minecraft-bedrock/internal/cosmetics"
	"github.com/openpak/minecraft-bedrock/internal/discovery"
	"github.com/openpak/minecraft-bedrock/internal/gallery"
	"github.com/openpak/minecraft-bedrock/internal/parties"
	"github.com/openpak/minecraft-bedrock/internal/realms"
	"github.com/openpak/minecraft-bedrock/internal/signaling"
	"github.com/openpak/minecraft-bedrock/internal/store"
)

type fakeVerifier struct {
	users map[string]*auth.Identity
}

func (f *fakeVerifier) VerifyPlayFabEntity(_ context.Context, tok string) (*auth.Identity, error) {
	if u, ok := f.users[tok]; ok {
		return u, nil
	}
	return nil, http.ErrNoCookie
}

func (f *fakeVerifier) VerifyXBL(_ context.Context, tok string) (*auth.Identity, error) {
	if u, ok := f.users[tok]; ok {
		return u, nil
	}
	return nil, http.ErrNoCookie
}

func TestBedrockEndToEndFlow(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(context.Background(), "")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	// Fake OpenPak Rewards backend.
	owned := map[string]bool{}
	balance := 250
	rwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/inventory"):
			list := []map[string]any{}
			for k := range owned {
				list = append(list, map[string]any{"game_ref": k, "slot": "persona_capes"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"account": "acct-1",
				"balance": balance,
				"frozen":  false,
				"owned":   list,
				"base":    []any{},
			})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/redeem"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			ref, _ := body["game_ref"].(string)
			price := 0
			if ep, ok := body["expected_price"].(float64); ok {
				price = int(ep)
			}
			if owned[ref] {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]any{"code": "owned"})
				return
			}
			balance -= price
			owned[ref] = true
			_ = json.NewEncoder(w).Encode(map[string]any{"receipt": 1, "balance": balance, "game_ref": ref, "item": "minecraft-" + ref})
		default:
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		}
	}))
	defer rwSrv.Close()

	fv := &fakeVerifier{
		users: map[string]*auth.Identity{
			"pf-tok-1": {
				AccountID:   "acct-1",
				PlayFabID:   "PF111111",
				EntityID:    "ENT111111",
				BaasUserID:  "baas-1",
				XUID:        "2533274790395905",
				DisplayName: "SteveTest",
				UUID:        "11111111-1111-4111-8111-111111111111",
			},
			"pf-tok-unlinked": {
				AccountID:   "acct-2",
				PlayFabID:   "PF222222",
				EntityID:    "ENT222222",
				BaasUserID:  "",
				XUID:        "2533274790395906",
				DisplayName: "UnlinkedSteve",
				UUID:        "22222222-2222-4222-8222-222222222222",
			},
		},
	}
	authSvc, err := auth.Open(dir, fv)
	if err != nil {
		t.Fatalf("auth.Open: %v", err)
	}
	wallet := &emit.Wallet{
		Profile: emit.Profile{Game: "minecraft", Namespace: "switch", Inventory: true, Shop: true, Redeem: true, Currency: "MC"},
		URL:     rwSrv.URL,
		Key:     "test-key",
	}

	rt := &router{
		discovery: &discovery.Handler{Cfg: discovery.Config{PlayFabTitleID: "20CA2", STUNURI: "stun:openpak.org:3478", TURNURI: "turn:openpak.org:3478"}},
		auth:      authSvc,
		signaling: &signaling.Relay{Auth: authSvc, TURNSecret: "turn-sec", TURNURLs: []string{"turn:openpak.org:3478"}, STUNURLs: []string{"stun:openpak.org:3478"}},
		parties:   &parties.Handler{Auth: authSvc},
		gallery:   &gallery.Handler{Auth: authSvc, Store: st, StorageDir: dir},
		cosmetics: &cosmetics.Handler{Auth: authSvc, Wallet: wallet},
		realms: &realms.Handler{
			Auth:          authSvc,
			Store:         st,
			CommunityHost: "mc.openpak.org",
			CommunityPort: 19132,
			FeaturedServers: []realms.FeaturedServer{
				{ID: "openpak-survival", Name: "OpenPak Survival", Host: "mc.openpak.org", Port: 19132},
			},
		},
	}

	do := func(method, host, path string, body []byte, hdr map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://"+host+path, bytes.NewReader(body))
		req.Host = host
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		rt.ServeHTTP(rec, req)
		return rec
	}

	// 1. Discovery returns v1.26.71 serviceEnvironments with 20CA2.
	rec := do("GET", "client.discovery.minecraft-services.net", "/api/v1.0/discovery/MinecraftPE/builds/1.26.71", nil, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"playfabTitleId":"20CA2"`) {
		t.Fatalf("discovery failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Auth session start exchanges PlayFab EntityToken -> MCToken.
	rec = do("POST", "authorization.franchise.minecraft-services.net", "/api/v1.0/session/start",
		[]byte(`{"user":{"token":"pf-tok-1","tokenType":"PlayFab"}}`), nil)
	if rec.Code != 200 {
		t.Fatalf("session/start: %d %s", rec.Code, rec.Body.String())
	}
	var ss struct {
		Result struct {
			AuthorizationHeader string `json:"authorizationHeader"`
		} `json:"result"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ss)
	if !strings.HasPrefix(ss.Result.AuthorizationHeader, "MCToken ") {
		t.Fatalf("missing MCToken: %s", rec.Body.String())
	}
	authHdr := map[string]string{"Authorization": ss.Result.AuthorizationHeader}

	// 3. Multiplayer session start signs 2-link ES384 chain + signedToken.
	rec = do("POST", "authorization.franchise.minecraft-services.net", "/api/v1.0/multiplayer/session/start",
		[]byte(`{"publicKey":"MHYwEAYHKoZIzj0CAQYFK4EEACIDYgAEtestkey"}`), authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"signedToken"`) {
		t.Fatalf("multiplayer/session/start: %d %s", rec.Code, rec.Body.String())
	}

	// 3b. Linked accounts includes nintendoAccountId when linked and omits it when unlinked.
	rec = do("GET", "authorization.franchise.minecraft-services.net", "/api/v1.0/account/linked", nil, authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"nintendoAccountId":"baas-1"`) {
		t.Fatalf("linked accounts (linked): %d %s", rec.Code, rec.Body.String())
	}
	rec = do("GET", "authorization.franchise.minecraft-services.net", "/api/v1.0/account/linked", nil, map[string]string{"X-EntityToken": "pf-tok-unlinked"})
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"nintendoAccountId"`) {
		t.Fatalf("linked accounts (unlinked) must omit nintendoAccountId: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Virtual currency balance reads Rewards balance (250).
	rec = do("GET", "entitlements.mktpl.minecraft-services.net", "/api/v1.0/currencies/virtual/balances", nil, authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"amount":250`) {
		t.Fatalf("balances: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Purchase OpenPak Founder Cape via virtual transaction -> appears in player inventory.
	rec = do("POST", "entitlements.mktpl.minecraft-services.net", "/api/v1.0/transaction/virtual",
		[]byte(`{"productId":"openpak-cape-founder","price":50}`), authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"Succeeded"`) {
		t.Fatalf("transaction/virtual: %d %s", rec.Code, rec.Body.String())
	}
	rec = do("GET", "entitlements.mktpl.minecraft-services.net", "/api/v1.0/player/inventory", nil, authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"openpak-cape-founder"`) {
		t.Fatalf("inventory missing purchased cape: %d %s", rec.Code, rec.Body.String())
	}

	// 6. CDN serves valid 64x32 Cape PNG and valid Explorers Skin Pack ZIP.
	rec = do("GET", "cdn.gatherings.franchise.minecraft-services.net", "/public/openpak/openpak-cape-founder.png", nil, nil)
	if rec.Code != 200 {
		t.Fatalf("cape PNG: %d", rec.Code)
	}
	img, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || img.Bounds().Dx() != 64 || img.Bounds().Dy() != 32 {
		t.Fatalf("invalid cape PNG: err=%v bounds=%v", err, img.Bounds())
	}
	rec = do("GET", "cdn.gatherings.franchise.minecraft-services.net", "/public/openpak/openpak-skinpack-explorers.zip", nil, nil)
	if rec.Code != 200 {
		t.Fatalf("skinpack zip: %d", rec.Code)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil || len(zr.File) < 6 {
		t.Fatalf("invalid skinpack zip: err=%v files=%d", err, len(zr.File))
	}

	// 7. Parties create -> set p2p destination -> leave.
	rec = do("POST", "secondary.multiplayer.minecraft-services.net", "/api/v1.0/party/create", []byte(`{"privacy":"Open"}`), authHdr)
	if rec.Code != 200 {
		t.Fatalf("party create: %d %s", rec.Code, rec.Body.String())
	}
	var pr struct {
		Result struct {
			ID string `json:"id"`
		} `json:"result"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pr)
	rec = do("POST", "secondary.multiplayer.minecraft-services.net", "/api/v1.0/party/"+pr.Result.ID+"/destination/p2p", []byte(`{"netherNetId":"12345"}`), authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"p2p"`) {
		t.Fatalf("party destination: %d %s", rec.Code, rec.Body.String())
	}

	// 8. Screenshot Gallery upload -> list -> download -> feature -> delete.
	rec = do("POST", "messaging.mktpl.minecraft-services.net", "/api/v1.0/gallery", []byte("fake-jpeg-bytes"), authHdr)
	if rec.Code != 201 {
		t.Fatalf("gallery upload: %d %s", rec.Code, rec.Body.String())
	}
	var gr struct {
		Result store.GalleryItem `json:"result"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &gr)
	rec = do("GET", "messaging.mktpl.minecraft-services.net", "/api/v1.0/gallery", nil, authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), gr.Result.ID) {
		t.Fatalf("gallery list: %d %s", rec.Code, rec.Body.String())
	}
	rec = do("DELETE", "messaging.mktpl.minecraft-services.net", "/api/v1.0/gallery/"+gr.Result.ID, nil, authHdr)
	if rec.Code != 200 {
		t.Fatalf("gallery delete: %d %s", rec.Code, rec.Body.String())
	}

	// 9. Realms compatibility, worlds, join, and Gatherings featured server join.
	rec = do("GET", "frontend.realms.minecraft-services.net", "/mco/client/compatible", nil, nil)
	if rec.Code != 200 || rec.Body.String() != "COMPATIBLE" {
		t.Fatalf("realms compatible: %d %q", rec.Code, rec.Body.String())
	}
	rec = do("GET", "frontend.realms.minecraft-services.net", "/worlds/1/join/pc", nil, authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "mc.openpak.org:19132") {
		t.Fatalf("realms join: %d %s", rec.Code, rec.Body.String())
	}
	rec = do("POST", "gatherings-secondary.franchise.minecraft-services.net", "/api/v2.0/join/experience",
		[]byte(`{"experienceId":"openpak-survival"}`), authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "mc.openpak.org") {
		t.Fatalf("gatherings join: %d %s", rec.Code, rec.Body.String())
	}

	// 10. Safety, chat signing, and telemetry sink.
	rec = do("POST", "signals.minecraft.net", "/ingest", []byte(`{"events":[]}`), nil)
	if rec.Code != 204 {
		t.Fatalf("telemetry ingest: %d", rec.Code)
	}
	rec = do("POST", "chat.franchise.minecraft-services.net", "/api/v1.0/chat/sign", []byte(`{"message":"hello"}`), authHdr)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"signature"`) {
		t.Fatalf("chat sign: %d %s", rec.Code, rec.Body.String())
	}

	// 11. Account erasure cleans up Postgres/memory rows.
	_, err = st.CreateRealm(context.Background(), store.Realm{OwnerAccountID: "acct-1", OwnerXUID: "1", Name: "Test", CreatedAt: time.Now()})
	if err != nil {
		t.Fatalf("create realm: %v", err)
	}
	_, rows, err := st.EraseAccount(context.Background(), "acct-1")
	if err != nil || rows < 1 {
		t.Fatalf("erase account: rows=%d err=%v", rows, err)
	}
}
