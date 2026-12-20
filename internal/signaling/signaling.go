// Package signaling implements Minecraft Bedrock's NetherNet WebRTC Signaling
// WebSocket (wss://signaling-*.franchise.minecraft-services.net/ws/v1.0/messaging/connect).
//
// It delivers coturn TURN REST credentials (TurnConfigResult), relays JSON-RPC
// 2.0 NetherNetMessage frames between connected peers, and tracks active
// peer-to-peer world sessions to emit OpenPak Rewards milestones
// (game_sessions.minecraft, minecraft_worlds_hosted, minecraft_4p_sessions).
package signaling

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-bedrock/internal/auth"
	"github.com/openpak/minecraft-bedrock/internal/ws"
)

// Relay is the NetherNet WebRTC signaling hub.
type Relay struct {
	Auth       *auth.Service
	Log        *slog.Logger
	TURNSecret string
	TURNURLs   []string
	STUNURLs   []string
	TURNTTL    time.Duration
	Rewards    *emit.Client
	SessionMin time.Duration
	Now        func() time.Time

	mu       sync.Mutex
	peers    map[string]*peer // networkId or xuid -> peer
	sessions map[string]*worldSession
}

type peer struct {
	id        string
	accountID string
	xuid      string
	legacy    bool
	c         *ws.Conn
	aliases   []string
}

type worldSession struct {
	hostAccount string
	hostPeerID  string
	legacy      bool
	startedAt   time.Time
	members     map[string]time.Time // accountID -> joinedAt
	emitted     map[string]bool      // metric:accountID -> emitted
}

func (r *Relay) now() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *Relay) log() *slog.Logger {
	if r.Log != nil {
		return r.Log
	}
	return slog.Default()
}

func (r *Relay) sessionMin() time.Duration {
	if r.SessionMin > 0 {
		return r.SessionMin
	}
	return emit.SessionMin()
}

// ServeHTTP upgrades and serves NetherNet WebRTC signaling sockets.
func (r *Relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	id, err := r.Auth.Authenticate(req)
	if err != nil {
		// Allow networkId-scoped signaling if X-Network-Id is supplied by local test harnesses,
		// otherwise require a valid MCToken / XBL3.0 / PlayFab EntityToken.
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	netID := extractNetworkID(req, id)
	legacy := strings.Contains(strings.ToLower(req.URL.Path), "/signaling/")
	protos := []string{}
	if raw := req.Header.Get("Sec-WebSocket-Protocol"); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if p = strings.TrimSpace(p); p != "" {
				protos = append(protos, p)
			}
		}
	}
	c, err := ws.Accept(w, req, protos...)
	if err != nil {
		r.log().Warn("signaling: upgrade failed", "err", err)
		return
	}
	p := &peer{
		id:        netID,
		accountID: id.AccountID,
		xuid:      id.XUID,
		legacy:    legacy,
		c:         c,
		aliases:   []string{netID},
	}
	r.register(p)
	r.log().Info("signaling: peer connected", "peer", netID, "legacy", legacy)
	defer func() {
		r.unregister(p)
		r.log().Info("signaling: peer disconnected", "peer", netID, "legacy", legacy)
		_ = c.Close()
	}()

	// Send initial TURN/STUN credentials push so NetherNet can gather relay candidates immediately.
	if legacy {
		if hello := r.legacyTurnConfigPush(netID); hello != nil {
			_ = c.WriteText(hello)
		}
	} else {
		if hello := r.turnConfigPush(netID); hello != nil {
			_ = c.WriteText(hello)
		}
	}

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		t := time.NewTicker(25 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if c.Ping() != nil {
					return
				}
			}
		}
	}()

	for {
		op, msg, err := c.Read()
		if err != nil {
			return
		}
		if op == ws.OpText {
			r.handleFrame(p, msg)
		} else if op == ws.OpBinary {
			r.log().Info("signaling: binary frame", "peer", p.id, "bytes", len(msg), "legacy", p.legacy)
		}
	}
}

func extractNetworkID(req *http.Request, id *auth.Identity) string {
	parts := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		if last != "" && !strings.EqualFold(last, "connect") && !strings.EqualFold(last, "signaling") {
			return last
		}
	}
	for _, k := range []string{"networkId", "netherNetId", "id"} {
		if v := strings.TrimSpace(req.URL.Query().Get(k)); v != "" {
			return v
		}
	}
	if id.XUID != "" {
		return id.XUID
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	return strconv.FormatUint(binary.BigEndian.Uint64(b[:])>>1, 10)
}

func (r *Relay) register(p *peer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.peers == nil {
		r.peers = make(map[string]*peer)
	}
	r.peers[p.id] = p
	if p.xuid != "" && p.xuid != p.id {
		r.peers[p.xuid] = p
		p.aliases = append(p.aliases, p.xuid)
	}
}

func (r *Relay) unregister(p *peer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range p.aliases {
		if r.peers[a] == p {
			delete(r.peers, a)
		}
	}
	for sid, sess := range r.sessions {
		delete(sess.members, p.accountID)
		if len(sess.members) == 0 || sess.hostPeerID == p.id {
			delete(r.sessions, sid)
		}
	}
}

func (r *Relay) handleFrame(sender *peer, raw []byte) {
	var frame map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&frame); err != nil {
		r.log().Info("signaling: non-json frame", "peer", sender.id, "bytes", len(raw), "legacy", sender.legacy)
		return
	}
	// JSON-RPC 2.0 request/notification (Bedrock v1.21+/v1.26+ SignalingService).
	if method, _ := frame["method"].(string); method != "" {
		r.handleJSONRPC(sender, frame, method)
		return
	}
	// Legacy flat NetherNet v1 envelope (Type/From/To/Message).
	if from := strVal(frame, "From", "from"); from != "" && from != sender.id {
		r.addAlias(sender, from)
	}
	to := strVal(frame, "To", "to")
	if to != "" {
		r.forwardLegacy(sender, to, frame)
		return
	}
	// Type 0 ping in NetherNet v1.
	if typeInt(frame["Type"]) == 0 && frame["Type"] != nil {
		r.sendJSON(sender, map[string]any{"Type": 0})
		return
	}
	keys := make([]string, 0, len(frame))
	for k := range frame {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	r.log().Info("signaling: unhandled frame", "peer", sender.id, "legacy", sender.legacy, "type", frame["Type"], "keys", strings.Join(keys, ","))
}

func (r *Relay) handleJSONRPC(sender *peer, frame map[string]any, method string) {
	id := frame["id"]
	params, _ := frame["params"].(map[string]any)
	switch strings.ToLower(method) {
	case "ping", "heartbeat":
		if id != nil {
			r.sendJSON(sender, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"ok": true}})
		}
	case "turnconfig", "getturnconfig", "turnauth", "requestturncredentials":
		res := r.buildTurnConfig(sender.id)
		if id != nil {
			r.sendJSON(sender, map[string]any{"jsonrpc": "2.0", "id": id, "result": res})
		}
	case "nethernetmessage", "signal", "sendmessage", "send":
		to := strVal(params, "to", "To", "netherNetId", "recipientId")
		if from := strVal(params, "from", "From", "senderId"); from != "" {
			r.addAlias(sender, from)
		}
		delivered := false
		if to != "" {
			if dst := r.lookup(to); dst != nil && dst != sender {
				outParams := make(map[string]any, len(params)+1)
				for k, v := range params {
					outParams[k] = v
				}
				outParams["from"] = sender.id
				outParams["From"] = sender.id
				r.sendJSON(dst, map[string]any{
					"jsonrpc": "2.0",
					"method":  method,
					"params":  outParams,
				})
				delivered = true
				r.recordPeerLink(dst, sender)
			}
		}
		if id != nil {
			r.sendJSON(sender, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"delivered": delivered}})
		}
	default:
		if id != nil {
			r.sendJSON(sender, map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
		}
	}
}

func (r *Relay) forwardLegacy(sender *peer, to string, frame map[string]any) {
	dst := r.lookup(to)
	if dst == nil || dst == sender {
		r.log().Info("signaling: legacy target missing", "from", sender.id, "to", to)
		return
	}
	out := map[string]any{
		"Type":    1,
		"From":    sender.id,
		"Message": frame["Message"],
	}
	if v, ok := frame["Type"]; ok {
		out["Type"] = v
	}
	if _, ok := frame["message"]; ok && out["Message"] == nil {
		out["Message"] = frame["message"]
	}
	r.log().Info("signaling: legacy relay", "from", sender.id, "to", dst.id)
	r.recordPeerLink(dst, sender)
	r.sendJSON(dst, out)
}

func (r *Relay) addAlias(p *peer, alias string) {
	if len(alias) == 0 || len(alias) > 128 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(p.aliases) >= 6 {
		return
	}
	if _, exists := r.peers[alias]; !exists {
		r.peers[alias] = p
		p.aliases = append(p.aliases, alias)
	}
}

func (r *Relay) lookup(id string) *peer {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.peers[id]
}

func (r *Relay) sendJSON(p *peer, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	_ = p.c.WriteText(b)
}

func (r *Relay) recordPeerLink(host, joiner *peer) {
	if host.accountID == "" || joiner.accountID == "" || host.accountID == joiner.accountID {
		return
	}
	now := r.now()
	r.mu.Lock()
	if r.sessions == nil {
		r.sessions = make(map[string]*worldSession)
	}
	sess := r.sessions[host.id]
	if sess == nil {
		sess = &worldSession{
			hostAccount: host.accountID,
			hostPeerID:  host.id,
			legacy:      host.legacy || joiner.legacy,
			startedAt:   now,
			members:     map[string]time.Time{host.accountID: now},
			emitted:     map[string]bool{},
		}
		r.sessions[host.id] = sess
	}
	if _, ok := sess.members[joiner.accountID]; !ok {
		sess.members[joiner.accountID] = now
	}
	r.mu.Unlock()
}

// TickRewards checks active NetherNet world sessions and emits OpenPak Rewards
// events once >= 2 distinct accounts have been connected for SessionMin.
func (r *Relay) TickRewards() int {
	if r.Rewards == nil || !r.Rewards.Enabled() {
		return 0
	}
	now := r.now()
	minDur := r.sessionMin()
	var pending []emit.Event

	r.mu.Lock()
	for sid, sess := range r.sessions {
		if len(sess.members) < 2 {
			continue
		}
		eligible := make([]string, 0, len(sess.members))
		for acct, joinedAt := range sess.members {
			if now.Sub(joinedAt) >= minDur {
				eligible = append(eligible, acct)
			}
		}
		if len(eligible) < 2 {
			continue
		}
		sort.Strings(eligible)
		sessionMetric := "game_sessions.minecraft"
		if sess.legacy {
			sessionMetric = "game_sessions.minecraft-legends"
		}
		for _, acct := range eligible {
			k := sessionMetric + ":" + acct
			if !sess.emitted[k] {
				sess.emitted[k] = true
				pending = append(pending, emit.Event{
					ID:      fmt.Sprintf("%s:nethernet:%s:%s", sessionMetric, sid, acct),
					Metric:  sessionMetric,
					Account: acct,
					Keys:    []string{"nethernet:" + sid},
					At:      now,
				})
			}
		}
		if sess.legacy {
			continue
		}
		// Host milestone (Minecraft Bedrock).
		hk := "minecraft_worlds_hosted:" + sess.hostAccount
		if !sess.emitted[hk] && now.Sub(sess.startedAt) >= minDur {
			sess.emitted[hk] = true
			pending = append(pending, emit.Event{
				ID:      fmt.Sprintf("minecraft_worlds_hosted:nethernet:%s:%s", sid, sess.hostAccount),
				Metric:  "minecraft_worlds_hosted",
				Account: sess.hostAccount,
				Keys:    []string{"host:" + sid},
				At:      now,
			})
		}
		// 4-player world session milestone.
		if len(eligible) >= 4 {
			for _, acct := range eligible {
				fk := "minecraft_4p_sessions:" + acct
				if !sess.emitted[fk] {
					sess.emitted[fk] = true
					pending = append(pending, emit.Event{
						ID:      fmt.Sprintf("minecraft_4p_sessions:nethernet:%s:%s", sid, acct),
						Metric:  "minecraft_4p_sessions",
						Account: acct,
						Keys:    []string{"4p:" + sid},
						At:      now,
					})
				}
			}
		}
	}
	r.mu.Unlock()

	for _, ev := range pending {
		r.Rewards.Event(ev)
	}
	return len(pending)
}

// LivePeers returns the count of active unique WebSocket connections.
func (r *Relay) LivePeers() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := map[*peer]bool{}
	for _, p := range r.peers {
		seen[p] = true
	}
	return len(seen)
}

func (r *Relay) buildTurnConfig(netID string) map[string]any {
	ttl := r.TURNTTL
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	expires := r.now().Add(ttl).Unix()
	username := fmt.Sprintf("%d:bedrock-%s", expires, netID)
	password := ""
	if r.TURNSecret != "" {
		mac := hmac.New(sha1.New, []byte(r.TURNSecret))
		mac.Write([]byte(username))
		password = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}
	var stuns, turns []string
	for _, u := range r.STUNURLs {
		if u = strings.TrimSpace(u); u != "" {
			stuns = append(stuns, u)
		}
	}
	for _, u := range r.TURNURLs {
		if u = strings.TrimSpace(u); u != "" {
			turns = append(turns, u)
		}
	}
	servers := make([]map[string]any, 0, max(len(turns), len(stuns)))
	switch {
	case len(turns) > 0:
		// Pair STUN and TURN URLs in the same TurnAuthServers entry matching
		// Microsoft's NetherNet contract. NetherNet v1 clients (e.g. Minecraft
		// Legends) unconditionally append an IceServer per TurnAuthServers entry
		// for its "stun" URL before appending another for "turn"; a TURN-only
		// entry leaves an empty IceServer URI that fails CreatePeerConnection.
		for i, tu := range turns {
			urls := make([]string, 0, 1+len(stuns))
			if i == 0 {
				urls = append(urls, stuns...)
			} else if len(stuns) > 0 {
				urls = append(urls, stuns[0])
			}
			urls = append(urls, tu)
			servers = append(servers, map[string]any{
				"Urls":       urls,
				"Username":   username,
				"Password":   password,
				"Credential": password,
			})
		}
	case len(stuns) > 0:
		for _, su := range stuns {
			servers = append(servers, map[string]any{"Urls": []string{su}})
		}
	}
	return map[string]any{
		"ExpirationInSeconds": int(ttl.Seconds()),
		"TurnAuthServers":     servers,
	}
}

func (r *Relay) legacyTurnConfigPush(netID string) []byte {
	cfgBytes, err := json.Marshal(r.buildTurnConfig(netID))
	if err != nil {
		return nil
	}
	b, _ := json.Marshal(map[string]any{
		"Type":    2,
		"From":    "Server",
		"Message": string(cfgBytes),
	})
	return b
}

func (r *Relay) turnConfigPush(netID string) []byte {
	cfg := r.buildTurnConfig(netID)
	b, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"method":  "TurnConfig",
		"params":  cfg,
	})
	return b
}

func typeInt(v any) int {
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	case float64:
		return int(n)
	case int:
		return n
	}
	return -1
}

func strVal(m map[string]any, keys ...string) string {
	for _, k := range keys {
		switch v := m[k].(type) {
		case string:
			if v != "" {
				return v
			}
		case json.Number:
			if s := v.String(); s != "" {
				return s
			}
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return ""
}
