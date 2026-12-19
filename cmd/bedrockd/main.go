// Command bedrockd serves OpenPak's Minecraft Bedrock backend
// (*.minecraft-services.net, *.minecraft.net, *.realms.minecraft-services.net,
// *.realms.minecraft.net) behind nx-baas / Traefik.
//
// Listeners:
//   - BEDROCK_ADDR        (:23590) HTTP + WebSocket API dispatched by Host & path
//   - BEDROCK_HEALTH_ADDR (:23591) GET /healthz and DELETE /internal/accounts/{id}/data
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-bedrock/internal/auth"
	"github.com/openpak/minecraft-bedrock/internal/cosmetics"
	"github.com/openpak/minecraft-bedrock/internal/discovery"
	"github.com/openpak/minecraft-bedrock/internal/gallery"
	"github.com/openpak/minecraft-bedrock/internal/parties"
	"github.com/openpak/minecraft-bedrock/internal/realms"
	"github.com/openpak/minecraft-bedrock/internal/safety"
	"github.com/openpak/minecraft-bedrock/internal/signaling"
	"github.com/openpak/minecraft-bedrock/internal/store"
)

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func readKeyFile(envKey, envFile string) string {
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v
	}
	if p := strings.TrimSpace(os.Getenv(envFile)); p != "" {
		if raw, err := os.ReadFile(p); err == nil {
			return strings.TrimSpace(string(raw))
		}
	}
	return ""
}

func splitCSV(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseFeaturedServers(raw string) []realms.FeaturedServer {
	var out []realms.FeaturedServer
	for i, part := range splitCSV(raw) {
		// Format: id=Name@host:port OR host:port
		id := "openpak-" + strconv.Itoa(i+1)
		name := "OpenPak Community Server"
		rest := part
		if k, v, ok := strings.Cut(part, "="); ok {
			id = strings.TrimSpace(k)
			rest = strings.TrimSpace(v)
		}
		if n, hp, ok := strings.Cut(rest, "@"); ok {
			name = strings.TrimSpace(n)
			rest = strings.TrimSpace(hp)
		}
		host, portStr, ok := strings.Cut(rest, ":")
		port := 19132
		if ok {
			if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
				port = p
			}
		}
		if host != "" {
			out = append(out, realms.FeaturedServer{
				ID:          id,
				Name:        name,
				Description: "Community-hosted OpenPak Bedrock server",
				Host:        host,
				Port:        port,
			})
		}
	}
	return out
}

type router struct {
	log       *slog.Logger
	discovery *discovery.Handler
	auth      *auth.Service
	signaling *signaling.Relay
	parties   *parties.Handler
	gallery   *gallery.Handler
	cosmetics *cosmetics.Handler
	realms    *realms.Handler
}

func (rt *router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(strings.Split(r.Host, ":")[0])
	path := strings.ToLower(strings.TrimRight(r.URL.Path, "/"))

	if rt.log != nil {
		rt.log.Info("request", "method", r.Method, "host", host, "path", r.URL.Path)
	}

	switch {
	// 1. Discovery
	case strings.Contains(host, "discovery.") || strings.HasPrefix(path, "/api/v1.0/discovery") || strings.HasPrefix(path, "/api/v2.0/discovery"):
		rt.discovery.ServeHTTP(w, r)

	// 2. NetherNet WebRTC Signaling WebSocket
	case strings.Contains(host, "signaling") || strings.HasPrefix(path, "/ws/"):
		rt.signaling.ServeHTTP(w, r)

	// 3. Auth & Multiplayer JWT certificate chain
	case strings.Contains(host, "authorization.") ||
		path == "/api/v1.0/session/start" || path == "/api/v1.0/session/refresh" || path == "/api/v1.0/session/renew" ||
		path == "/api/v1.0/multiplayer/session/start" || path == "/api/v1.0/account/linked":
		rt.auth.ServeHTTP(w, r)

	// 4. Screenshot Gallery
	case strings.HasPrefix(path, "/api/v1.0/gallery"):
		rt.gallery.ServeHTTP(w, r)

	// 5. Bedrock Parties & Invites
	case strings.HasPrefix(path, "/api/v1.0/party") || path == "/api/v1.0/game/invite":
		rt.parties.ServeHTTP(w, r)

	// 6. Realms frontend & payments
	case strings.Contains(host, "realms."):
		rt.realms.ServeRealms(w, r)

	// 7. Gatherings & Featured Servers
	case strings.Contains(host, "gatherings") && !strings.HasPrefix(path, "/public/") ||
		strings.Contains(host, "allocation.multiplayer.") ||
		strings.HasPrefix(path, "/api/v2.0/join") || strings.HasPrefix(path, "/api/v2.0/dataquery"):
		rt.realms.ServeGatherings(w, r)

	// 8. CDN / Dressing Room / Entitlements / Persona / Store / OpenPak Rewards Shop
	case strings.HasPrefix(path, "/public/openpak/") ||
		strings.Contains(host, "entitlements.") || strings.Contains(host, "persona") || strings.Contains(host, "store.mktpl.") ||
		strings.HasPrefix(path, "/api/v1.0/currencies") || strings.HasPrefix(path, "/api/v1.0/player/inventory") ||
		strings.HasPrefix(path, "/api/v1.0/inventory/") || strings.HasPrefix(path, "/api/v1.0/transaction/") ||
		strings.HasPrefix(path, "/api/persona/") || strings.HasPrefix(path, "/api/v1.0/layout") ||
		strings.HasPrefix(path, "/api/v2.0/layout") || strings.HasPrefix(path, "/api/v1.0/search/"):
		rt.cosmetics.ServeHTTP(w, r)

	// 9. Safety, Chat, Messaging, Telemetry
	default:
		safety.ServeHTTP(w, r)
	}
}

func main() {
	addr := flag.String("addr", env("BEDROCK_ADDR", ":23590"), "HTTP/WS listen address")
	healthAddr := flag.String("health-addr", env("BEDROCK_HEALTH_ADDR", ":23591"), "health and internal erasure address")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	storageDir := env("BEDROCK_STORAGE_DIR", "./data")
	dbURL := strings.TrimSpace(os.Getenv("BEDROCK_DATABASE_URL"))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, dbURL)
	if err != nil {
		log.Error("store open failed", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	nxKey := env("NX_INTERNAL_KEY", os.Getenv("OPENPAK_INTERNAL_KEY"))
	verifier := &auth.HTTPVerifier{
		PlayFabURL: env("PLAYFAB_INTERNAL_URL", "http://127.0.0.1:22651"),
		PlayFabKey: env("PLAYFAB_INTERNAL_KEY", nxKey),
		XBLURL:     env("XBL_INTERNAL_URL", "http://openpak-xbl:23513"),
		XBLKey:     env("XBL_INTERNAL_KEY", nxKey),
	}
	authSvc, err := auth.Open(storageDir, verifier)
	if err != nil {
		log.Error("auth init failed", "err", err)
		os.Exit(1)
	}

	rw := emit.FromEnv("minecraft-bedrock")
	if rw.Enabled() {
		defer func() {
			flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			rw.Close(flushCtx)
		}()
		log.Info("rewards emitter enabled")
	}

	var wallet *emit.Wallet
	if rwURL := strings.TrimSpace(os.Getenv("REWARDS_EVENTS_URL")); rwURL != "" {
		if rwKey := readKeyFile("REWARDS_EVENTS_KEY", "REWARDS_EVENTS_KEY_FILE"); rwKey != "" {
			wallet = &emit.Wallet{
				Profile: emit.Profile{
					Game:      env("BEDROCK_REWARDS_GAME", "minecraft"),
					Namespace: "switch",
					Inventory: true,
					Shop:      true,
					Redeem:    true,
					Currency:  "MC",
				},
				URL: rwURL,
				Key: rwKey,
			}
			log.Info("rewards wallet enabled", "game", wallet.Profile.Game)
		}
	}

	turnURLs := splitCSV(env("VOICE_TURN_URLS", "turn:openpak.org:3478"))
	stunURLs := splitCSV(env("VOICE_STUN_URLS", "stun:openpak.org:3478"))
	realmPort, _ := strconv.Atoi(env("BEDROCK_REALM_PORT", "19132"))

	sigRelay := &signaling.Relay{
		Auth:       authSvc,
		Log:        log,
		TURNSecret: os.Getenv("VOICE_TURN_SECRET"),
		TURNURLs:   turnURLs,
		STUNURLs:   stunURLs,
		Rewards:    rw,
	}
	galHandler := &gallery.Handler{
		Auth:       authSvc,
		Store:      st,
		StorageDir: storageDir,
		Rewards:    rw,
	}
	cosHandler := &cosmetics.Handler{
		Auth:   authSvc,
		Wallet: wallet,
	}
	rmHandler := &realms.Handler{
		Auth:            authSvc,
		Store:           st,
		Rewards:         rw,
		CommunityHost:   os.Getenv("BEDROCK_REALM_HOST"),
		CommunityPort:   realmPort,
		FeaturedServers: parseFeaturedServers(os.Getenv("BEDROCK_FEATURED_SERVERS")),
	}

	rt := &router{
		log: log,
		discovery: &discovery.Handler{
			Cfg: discovery.Config{
				PlayFabTitleID: env("BEDROCK_PLAYFAB_TITLE_ID", "20CA2"),
				STUNURI:        firstOr(stunURLs, "stun:openpak.org:3478"),
				TURNURI:        firstOr(turnURLs, "turn:openpak.org:3478"),
			},
		},
		auth:      authSvc,
		signaling: sigRelay,
		parties:   &parties.Handler{Auth: authSvc},
		gallery:   galHandler,
		cosmetics: cosHandler,
		realms:    rmHandler,
	}

	// Background Rewards session ticker for NetherNet P2P worlds.
	if rw.Enabled() {
		go func() {
			t := time.NewTicker(30 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					sigRelay.TickRewards()
				}
			}
		}()
	}

	eraseKey := env("ACCOUNT_ERASE_KEY", nxKey)
	hm := http.NewServeMux()
	hm.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":          "ok",
			"signaling_peers": sigRelay.LivePeers(),
			"cosmetics":       len(cosmetics.Catalog),
		})
	})
	hm.HandleFunc("DELETE /internal/accounts/{id}/data", func(w http.ResponseWriter, r *http.Request) {
		if eraseKey == "" {
			http.Error(w, "erasure disabled", http.StatusServiceUnavailable)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if len(got) != len(eraseKey) || subtle.ConstantTimeCompare([]byte(got), []byte(eraseKey)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		acctID := strings.TrimSpace(r.PathValue("id"))
		if acctID == "" {
			http.Error(w, "missing account id", http.StatusBadRequest)
			return
		}
		galIDs, rows, err := st.EraseAccount(r.Context(), acctID)
		if err != nil {
			http.Error(w, "erase failed", http.StatusInternalServerError)
			return
		}
		for _, gid := range galIDs {
			galHandler.DeleteBlob(gid)
		}
		log.Info("account erased", "account_id", acctID, "rows", rows)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"service": "minecraft-bedrock", "rows": rows})
	})

	apiSrv := &http.Server{Addr: *addr, Handler: rt, ReadHeaderTimeout: 10 * time.Second}
	healthSrv := &http.Server{Addr: *healthAddr, Handler: hm, ReadHeaderTimeout: 5 * time.Second}

	errCh := make(chan error, 2)
	go func() {
		log.Info("bedrockd listening", "addr", *addr)
		errCh <- apiSrv.Serve(mustListen("tcp", *addr))
	}()
	go func() {
		log.Info("bedrockd health listening", "addr", *healthAddr)
		errCh <- healthSrv.Serve(mustListen("tcp", *healthAddr))
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("listener failed", "err", err)
			os.Exit(1)
		}
	}

	shCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	_ = apiSrv.Shutdown(shCtx)
	_ = healthSrv.Shutdown(shCtx)
}

func firstOr(ss []string, def string) string {
	if len(ss) > 0 && ss[0] != "" {
		return ss[0]
	}
	return def
}

func mustListen(network, addr string) netListener {
	l, err := netListen(network, addr)
	if err != nil {
		slog.Error("listen failed", "addr", addr, "err", err)
		os.Exit(1)
	}
	return l
}
