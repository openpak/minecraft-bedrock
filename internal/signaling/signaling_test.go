package signaling

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	emit "github.com/openpak/rewards-emit"

	"github.com/openpak/minecraft-bedrock/internal/auth"
)

type stubVerifier struct {
	users map[string]*auth.Identity
}

func (s *stubVerifier) VerifyPlayFabEntity(_ context.Context, tok string) (*auth.Identity, error) {
	if id, ok := s.users[tok]; ok {
		return id, nil
	}
	return nil, http.ErrNoCookie
}

func (s *stubVerifier) VerifyXBL(_ context.Context, tok string) (*auth.Identity, error) {
	if id, ok := s.users[tok]; ok {
		return id, nil
	}
	return nil, http.ErrNoCookie
}

type wsClient struct {
	conn net.Conn
	br   *bufio.Reader
}

func dialWS(t *testing.T, addr, path, authHdr string) *wsClient {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	var keyBytes [16]byte
	_, _ = rand.Read(keyBytes[:])
	key := base64.StdEncoding.EncodeToString(keyBytes[:])
	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: signaling-usa.franchise.minecraft-services.net\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Authorization: " + authHdr + "\r\n\r\n"
	if _, err := c.Write([]byte(req)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	br := bufio.NewReader(c)
	line, err := br.ReadString('\n')
	if err != nil || !strings.Contains(line, "101") {
		t.Fatalf("handshake status: %q err=%v", line, err)
	}
	for {
		h, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("read headers: %v", err)
		}
		if h == "\r\n" || h == "\n" {
			break
		}
	}
	return &wsClient{conn: c, br: br}
}

func (w *wsClient) readText(t *testing.T) []byte {
	t.Helper()
	_ = w.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var hdr [2]byte
	if _, err := io.ReadFull(w.br, hdr[:]); err != nil {
		t.Fatalf("read frame hdr: %v", err)
	}
	n := int64(hdr[1] & 0x7f)
	if n == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(w.br, ext[:]); err != nil {
			t.Fatalf("read len16: %v", err)
		}
		n = int64(binary.BigEndian.Uint16(ext[:]))
	} else if n == 127 {
		var ext [8]byte
		if _, err := io.ReadFull(w.br, ext[:]); err != nil {
			t.Fatalf("read len64: %v", err)
		}
		n = int64(binary.BigEndian.Uint64(ext[:]))
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(w.br, buf); err != nil {
		t.Fatalf("read payload: %v", err)
	}
	return buf
}

func (w *wsClient) writeText(t *testing.T, payload []byte) {
	t.Helper()
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	hdr := make([]byte, 0, 14)
	hdr = append(hdr, 0x81) // FIN + text
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n < 65536:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 0x80|127, 0, 0, 0, 0, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
	}
	hdr = append(hdr, mask[:]...)
	masked := make([]byte, n)
	for i := range payload {
		masked[i] = payload[i] ^ mask[i&3]
	}
	if _, err := w.conn.Write(append(hdr, masked...)); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

func (w *wsClient) close() { _ = w.conn.Close() }

func TestSignalingRelayAndRewards(t *testing.T) {
	dir := t.TempDir()
	fv := &stubVerifier{users: map[string]*auth.Identity{
		"tok-host":  {AccountID: "acct-host", XUID: "1001", DisplayName: "Host", UUID: "00000000-0000-4000-8000-000000000001"},
		"tok-join1": {AccountID: "acct-j1", XUID: "1002", DisplayName: "Join1", UUID: "00000000-0000-4000-8000-000000000002"},
		"tok-join2": {AccountID: "acct-j2", XUID: "1003", DisplayName: "Join2", UUID: "00000000-0000-4000-8000-000000000003"},
		"tok-join3": {AccountID: "acct-j3", XUID: "1004", DisplayName: "Join3", UUID: "00000000-0000-4000-8000-000000000004"},
	}}
	authSvc, err := auth.Open(dir, fv)
	if err != nil {
		t.Fatalf("auth.Open: %v", err)
	}

	var mu sync.Mutex
	var gotEvents []map[string]any
	rwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Events []map[string]any `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		gotEvents = append(gotEvents, body.Events...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer rwSrv.Close()

	em := emit.New(emit.Config{
		URL:    rwSrv.URL,
		Key:    "k",
		Source: "minecraft-bedrock",
		Flush:  50 * time.Millisecond,
	})
	defer em.Close(context.Background())

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	relay := &Relay{
		Auth:       authSvc,
		TURNSecret: "turn-secret",
		STUNURLs:   []string{"stun:openpak.org:3478"},
		TURNURLs:   []string{"turn:openpak.org:3478"},
		Rewards:    em,
		SessionMin: 5 * time.Minute,
		Now: func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return now
		},
	}

	srv := httptest.NewServer(relay)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	mint := func(id *auth.Identity) string {
		tok, _, err := authSvc.IssueMCToken(id)
		if err != nil {
			t.Fatalf("IssueMCToken: %v", err)
		}
		return "MCToken " + tok
	}

	// Connect host and 3 joiners over real WebSockets.
	cHost := dialWS(t, addr, "/ws/v1.0/messaging/connect/net-host", mint(fv.users["tok-host"]))
	defer cHost.close()
	cJ1 := dialWS(t, addr, "/ws/v1.0/messaging/connect/net-j1", mint(fv.users["tok-join1"]))
	defer cJ1.close()
	cJ2 := dialWS(t, addr, "/ws/v1.0/messaging/connect/net-j2", mint(fv.users["tok-join2"]))
	defer cJ2.close()
	cJ3 := dialWS(t, addr, "/ws/v1.0/messaging/connect/net-j3", mint(fv.users["tok-join3"]))
	defer cJ3.close()

	// Every peer receives an automatic TurnConfig push with coturn HMAC credentials.
	for i, c := range []*wsClient{cHost, cJ1, cJ2, cJ3} {
		msg := c.readText(t)
		if !strings.Contains(string(msg), `"TurnConfig"`) || !strings.Contains(string(msg), `"TurnAuthServers"`) {
			t.Fatalf("peer %d initial push missing TurnConfig: %s", i, string(msg))
		}
	}

	// Each joiner sends a JSON-RPC 2.0 NetherNetMessage offer to net-host.
	for idx, c := range []*wsClient{cJ1, cJ2, cJ3} {
		req, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      idx + 1,
			"method":  "NetherNetMessage",
			"params": map[string]any{
				"to":      "net-host",
				"message": "CONNECTREQUEST 12345 v=0",
			},
		})
		c.writeText(t, req)
		ack := c.readText(t)
		if !strings.Contains(string(ack), `"delivered":true`) {
			t.Fatalf("joiner %d ack: %s", idx, string(ack))
		}
		fwd := cHost.readText(t)
		if !strings.Contains(string(fwd), "CONNECTREQUEST 12345") {
			t.Fatalf("host did not receive forwarded offer from joiner %d: %s", idx, string(fwd))
		}
	}

	// Before SessionMin elapses, TickRewards emits 0 events.
	if n := relay.TickRewards(); n != 0 {
		t.Fatalf("expected 0 rewards before SessionMin, got %d", n)
	}

	// Advance clock by 6 minutes -> 4 game_sessions.minecraft + 1 minecraft_worlds_hosted + 4 minecraft_4p_sessions = 9 events.
	nowMu.Lock()
	now = now.Add(6 * time.Minute)
	nowMu.Unlock()

	if n := relay.TickRewards(); n != 9 {
		t.Fatalf("expected 9 rewards events for 4-player session, got %d", n)
	}
	// Second tick must be idempotent (0 new events).
	if n := relay.TickRewards(); n != 0 {
		t.Fatalf("expected 0 duplicate rewards events, got %d", n)
	}

	// Wait briefly for async emitter flush to rwSrv.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		cnt := len(gotEvents)
		mu.Unlock()
		if cnt >= 9 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(gotEvents) != 9 {
		t.Fatalf("expected 9 flushed events at rewards server, got %d", len(gotEvents))
	}
	metrics := map[string]int{}
	for _, ev := range gotEvents {
		m, _ := ev["metric"].(string)
		metrics[m]++
	}
	if metrics["game_sessions.minecraft"] != 4 || metrics["minecraft_worlds_hosted"] != 1 || metrics["minecraft_4p_sessions"] != 4 {
		t.Fatalf("unexpected metric breakdown: %+v", metrics)
	}
}

func TestSignalingLegacyNetherNetV1(t *testing.T) {
	verifier := &stubVerifier{users: map[string]*auth.Identity{
		"pf-host": {AccountID: "acct-host", PlayFabID: "PFH", XUID: "253500010", DisplayName: "Host"},
		"pf-join": {AccountID: "acct-join", PlayFabID: "PFJ", XUID: "253500011", DisplayName: "Join"},
	}}
	authSvc, err := auth.Open("", verifier)
	if err != nil {
		t.Fatalf("auth.Open: %v", err)
	}
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex

	var (
		mu        sync.Mutex
		gotEvents []map[string]any
	)
	rwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Events []map[string]any `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		gotEvents = append(gotEvents, body.Events...)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer rwSrv.Close()
	rw := emit.New(emit.Config{
		URL:    rwSrv.URL,
		Key:    "k",
		Source: "minecraft-bedrock",
		Flush:  50 * time.Millisecond,
	})
	defer rw.Close(context.Background())

	relay := &Relay{
		Auth:       authSvc,
		TURNSecret: "turn-secret",
		TURNURLs:   []string{"turn:openpak.org:3478"},
		STUNURLs:   []string{"stun:openpak.org:3478"},
		Rewards:    rw,
		SessionMin: 5 * time.Minute,
		Now: func() time.Time {
			nowMu.Lock()
			defer nowMu.Unlock()
			return now
		},
	}
	srv := httptest.NewServer(relay)
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")

	tokHost, _, _ := authSvc.IssueMCToken(verifier.users["pf-host"])
	tokJoin, _, _ := authSvc.IssueMCToken(verifier.users["pf-join"])

	cHost := dialWS(t, addr, "/ws/v1.0/signaling/6021874273537191924", "MCToken "+tokHost)
	defer cHost.conn.Close()
	cJoin := dialWS(t, addr, "/ws/v1.0/signaling/14425784168317347639", "MCToken "+tokJoin)
	defer cJoin.conn.Close()

	// Both peers must receive flat NetherNet v1 Type=2 Server Credentials containing Password.
	for _, c := range []*wsClient{cHost, cJoin} {
		raw := c.readText(t)
		var env struct {
			Type    int    `json:"Type"`
			From    string `json:"From"`
			Message string `json:"Message"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatalf("unmarshal legacy creds: %v (%s)", err, string(raw))
		}
		if env.Type != 2 || env.From != "Server" || !strings.Contains(env.Message, `"TurnAuthServers"`) || !strings.Contains(env.Message, `"Password"`) {
			t.Fatalf("unexpected legacy creds envelope: %+v", env)
		}
		var turnCfg struct {
			TurnAuthServers []struct {
				Username string   `json:"Username"`
				Password string   `json:"Password"`
				Urls     []string `json:"Urls"`
			} `json:"TurnAuthServers"`
		}
		if err := json.Unmarshal([]byte(env.Message), &turnCfg); err != nil {
			t.Fatalf("unmarshal TurnConfig message: %v", err)
		}
		if len(turnCfg.TurnAuthServers) != 1 {
			t.Fatalf("expected 1 combined TurnAuthServers entry, got %d: %+v", len(turnCfg.TurnAuthServers), turnCfg.TurnAuthServers)
		}
		got := turnCfg.TurnAuthServers[0]
		if got.Username == "" || got.Password == "" || len(got.Urls) != 2 || !strings.HasPrefix(got.Urls[0], "stun:") || !strings.HasPrefix(got.Urls[1], "turn:") {
			t.Fatalf("expected paired stun+turn URLs with credentials in single entry, got %+v", got)
		}
	}

	// Joiner sends Type=1 CONNECTREQUEST to Host -> Host receives it with From=joiner.
	sig, _ := json.Marshal(map[string]any{
		"Type":    1,
		"To":      "6021874273537191924",
		"Message": "CONNECTREQUEST 99999 v=0",
	})
	cJoin.writeText(t, sig)
	fwd := cHost.readText(t)
	if !strings.Contains(string(fwd), `"Type":1`) || !strings.Contains(string(fwd), `"From":"14425784168317347639"`) || !strings.Contains(string(fwd), "CONNECTREQUEST 99999") {
		t.Fatalf("unexpected forwarded legacy signal: %s", string(fwd))
	}

	// Advance clock -> TickRewards emits game_sessions.minecraft-legends for both players.
	nowMu.Lock()
	now = now.Add(6 * time.Minute)
	nowMu.Unlock()
	if n := relay.TickRewards(); n != 2 {
		t.Fatalf("expected 2 legends rewards events, got %d", n)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		cnt := len(gotEvents)
		mu.Unlock()
		if cnt >= 2 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, ev := range gotEvents {
		if ev["metric"] != "game_sessions.minecraft-legends" {
			t.Fatalf("unexpected metric %v, want game_sessions.minecraft-legends", ev["metric"])
		}
	}
}
