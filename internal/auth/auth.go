// Package auth implements Minecraft Bedrock's authorization service
// (authorization.franchise.minecraft-services.net):
//   - POST /api/v1.0/session/start (exchanges PlayFab EntityToken or XBL3.0 token -> MCToken)
//   - POST /api/v1.0/session/refresh, /api/v1.0/session/renew
//   - POST /api/v1.0/multiplayer/session/start (signs Bedrock ECDSA P-384 multiplayer JWT chain)
//   - GET  /api/v1.0/account/linked
package auth

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	mcTokenTTL = 24 * time.Hour
	mpChainTTL = 24 * time.Hour
	issuerURL  = "https://authorization.franchise.minecraft-services.net"
)

// Identity is an authenticated Bedrock player resolved from MCToken, PlayFab, or XBL.
type Identity struct {
	AccountID   string `json:"account_id"`
	PlayFabID   string `json:"playfab_id"`
	EntityID    string `json:"entity_id"`
	BaasUserID  string `json:"baas_user_id"`
	XUID        string `json:"xuid"`
	DisplayName string `json:"display_name"`
	UUID        string `json:"uuid"`
}

// Verifier resolves upstream PlayFab or XBL tokens.
type Verifier interface {
	VerifyPlayFabEntity(ctx context.Context, entityToken string) (*Identity, error)
	VerifyXBL(ctx context.Context, xblHeader string) (*Identity, error)
}

// HTTPVerifier calls openpak/playfab and openpak/xbl internal verification endpoints.
type HTTPVerifier struct {
	PlayFabURL string
	PlayFabKey string
	XBLURL     string
	XBLKey     string
	Client     *http.Client
}

func (v *HTTPVerifier) client() *http.Client {
	if v.Client != nil {
		return v.Client
	}
	return &http.Client{Timeout: 5 * time.Second}
}

func (v *HTTPVerifier) VerifyPlayFabEntity(ctx context.Context, entityToken string) (*Identity, error) {
	if strings.TrimSpace(v.PlayFabURL) == "" {
		return nil, errors.New("playfab verifier not configured")
	}
	body, _ := json.Marshal(map[string]string{"entity_token": entityToken})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(v.PlayFabURL, "/")+"/internal/v1/entity/verify", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if v.PlayFabKey != "" {
		req.Header.Set("X-Internal-Key", v.PlayFabKey)
	}
	resp, err := v.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("playfab verify status %d", resp.StatusCode)
	}
	var out struct {
		AccountID   string `json:"account_id"`
		PlayFabID   string `json:"playfab_id"`
		EntityID    string `json:"entity_id"`
		BaasUserID  string `json:"baas_user_id"`
		XUID        string `json:"xuid"`
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&out); err != nil {
		return nil, err
	}
	id := &Identity{
		AccountID:   out.AccountID,
		PlayFabID:   out.PlayFabID,
		EntityID:    out.EntityID,
		BaasUserID:  out.BaasUserID,
		XUID:        out.XUID,
		DisplayName: out.DisplayName,
		UUID:        deterministicUUID("mc:" + out.AccountID),
	}
	if id.DisplayName == "" {
		id.DisplayName = out.PlayFabID
	}
	if id.XUID == "" {
		id.XUID = deterministicXUID(out.AccountID)
	}
	return id, nil
}

func (v *HTTPVerifier) VerifyXBL(ctx context.Context, xblHeader string) (*Identity, error) {
	if strings.TrimSpace(v.XBLURL) == "" {
		return nil, errors.New("xbl verifier not configured")
	}
	body, _ := json.Marshal(map[string]string{"xbox_token": xblHeader})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(v.XBLURL, "/")+"/internal/v1/xsts/verify", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if v.XBLKey != "" {
		req.Header.Set("X-Internal-Key", v.XBLKey)
	}
	resp, err := v.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("xbl verify status %d", resp.StatusCode)
	}
	var out struct {
		AccountID string `json:"account_id"`
		XUID      string `json:"xuid"`
		Gamertag  string `json:"gamertag"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&out); err != nil {
		return nil, err
	}
	return &Identity{
		AccountID:   out.AccountID,
		XUID:        out.XUID,
		DisplayName: out.Gamertag,
		UUID:        deterministicUUID("mc:" + out.AccountID),
	}, nil
}

// Service signs and validates MCTokens and Bedrock multiplayer JWT certificate chains.
type Service struct {
	key      *ecdsa.PrivateKey
	pubB64   string
	verifier Verifier
	now      func() time.Time
}

// Open loads or creates a persistent ECDSA P-384 signing key in dir (in-memory if dir == "").
func Open(dir string, verifier Verifier) (*Service, error) {
	var priv *ecdsa.PrivateKey
	keyPath := ""
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		keyPath = filepath.Join(dir, "bedrock-signing.pem")
		if raw, err := os.ReadFile(keyPath); err == nil {
			blk, _ := pem.Decode(raw)
			if blk != nil {
				if k, err := x509.ParseECPrivateKey(blk.Bytes); err == nil {
					priv = k
				}
			}
		}
	}
	if priv == nil {
		var err error
		priv, err = ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
		if err != nil {
			return nil, err
		}
		if keyPath != "" {
			der, err := x509.MarshalECPrivateKey(priv)
			if err != nil {
				return nil, err
			}
			pemBytes := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
			_ = os.WriteFile(keyPath, pemBytes, 0o600)
		}
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, err
	}
	return &Service{
		key:      priv,
		pubB64:   base64.StdEncoding.EncodeToString(pubDER),
		verifier: verifier,
		now:      time.Now,
	}, nil
}

// PublicKeyBase64 returns the service's SPKI ECDSA P-384 public key (base64).
func (s *Service) PublicKeyBase64() string { return s.pubB64 }

// IssueMCToken mints a signed ES384 Bedrock MCToken JWT.
func (s *Service) IssueMCToken(id *Identity) (string, time.Time, error) {
	now := s.now().UTC()
	exp := now.Add(mcTokenTTL)
	claims := map[string]any{
		"iss":         issuerURL,
		"sub":         id.AccountID,
		"iat":         now.Unix(),
		"nbf":         now.Add(-30 * time.Second).Unix(),
		"exp":         exp.Unix(),
		"xid":         id.XUID,
		"pfid":        id.PlayFabID,
		"eid":         id.EntityID,
		"baas":        id.BaasUserID,
		"mcid":        id.UUID,
		"displayName": id.DisplayName,
		"tid":         "2047319603",
	}
	tok, err := s.signES384(map[string]any{"alg": "ES384", "typ": "JWT", "x5u": s.pubB64}, claims)
	return tok, exp, err
}

// VerifyMCToken validates an MCToken (with or without "MCToken " prefix).
func (s *Service) VerifyMCToken(raw string) (*Identity, error) {
	tok := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(tok), "mctoken ") {
		tok = strings.TrimSpace(tok[len("mctoken "):])
	} else if strings.HasPrefix(strings.ToLower(tok), "bearer ") {
		tok = strings.TrimSpace(tok[len("bearer "):])
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed jwt")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 96 {
		return nil, errors.New("bad es384 signature length")
	}
	sum := sha512.Sum384([]byte(parts[0] + "." + parts[1]))
	r := new(big.Int).SetBytes(sig[:48])
	sv := new(big.Int).SetBytes(sig[48:])
	if !ecdsa.Verify(&s.key.PublicKey, sum[:], r, sv) {
		return nil, errors.New("invalid jwt signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var c struct {
		Sub         string `json:"sub"`
		Exp         int64  `json:"exp"`
		XID         string `json:"xid"`
		PFID        string `json:"pfid"`
		EID         string `json:"eid"`
		Baas        string `json:"baas"`
		MCID        string `json:"mcid"`
		DisplayName string `json:"displayName"`
	}
	if err := json.Unmarshal(payload, &c); err != nil {
		return nil, err
	}
	if c.Sub == "" || c.Exp <= s.now().UTC().Unix() {
		return nil, errors.New("expired or empty subject")
	}
	return &Identity{
		AccountID:   c.Sub,
		PlayFabID:   c.PFID,
		EntityID:    c.EID,
		BaasUserID:  c.Baas,
		XUID:        c.XID,
		DisplayName: c.DisplayName,
		UUID:        c.MCID,
	}, nil
}

// Authenticate extracts an Identity from MCToken, Bearer, XBL3.0, or X-EntityToken headers.
func (s *Service) Authenticate(r *http.Request) (*Identity, error) {
	authz := strings.TrimSpace(r.Header.Get("Authorization"))
	if authz != "" {
		low := strings.ToLower(authz)
		if strings.HasPrefix(low, "mctoken ") || strings.HasPrefix(low, "bearer ") {
			if id, err := s.VerifyMCToken(authz); err == nil {
				return id, nil
			}
		}
		if strings.HasPrefix(low, "xbl3.0 ") && s.verifier != nil {
			return s.verifier.VerifyXBL(r.Context(), authz)
		}
	}
	if et := strings.TrimSpace(r.Header.Get("X-EntityToken")); et != "" && s.verifier != nil {
		return s.verifier.VerifyPlayFabEntity(r.Context(), et)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		if id, err := s.VerifyMCToken(q); err == nil {
			return id, nil
		}
	}
	return nil, errors.New("unauthenticated")
}

// IssueMultiplayerChain signs a standard Bedrock 2-link ES384 JWT certificate chain
// binding the client's SPKI public key to their OpenPak Bedrock identity.
func (s *Service) IssueMultiplayerChain(id *Identity, clientPubKey string) ([]string, string, error) {
	now := s.now().UTC()
	exp := now.Add(mpChainTTL)
	if strings.TrimSpace(clientPubKey) == "" {
		clientPubKey = s.pubB64
	}
	hdr := map[string]any{"alg": "ES384", "x5u": s.pubB64}
	// Link 1: OpenPak root certifying itself (standard Mojang root-to-identity chain shape).
	link1, err := s.signES384(hdr, map[string]any{
		"certificateAuthority": true,
		"exp":                  exp.Unix(),
		"iat":                  now.Unix(),
		"nbf":                  now.Add(-60 * time.Second).Unix(),
		"identityPublicKey":    s.pubB64,
	})
	if err != nil {
		return nil, "", err
	}
	// Link 2: identity certificate binding clientPubKey + extraData.
	link2, err := s.signES384(hdr, map[string]any{
		"exp":               exp.Unix(),
		"iat":               now.Unix(),
		"nbf":               now.Add(-60 * time.Second).Unix(),
		"identityPublicKey": clientPubKey,
		"extraData": map[string]any{
			"XUID":        id.XUID,
			"identity":    id.UUID,
			"displayName": id.DisplayName,
			"titleId":     "2047319603",
		},
	})
	if err != nil {
		return nil, "", err
	}
	// Signed multiplayer JWT (modern v1.21+/v1.26+ signedToken field).
	signedToken, err := s.signES384(map[string]any{"alg": "ES384", "typ": "JWT", "x5u": s.pubB64}, map[string]any{
		"iss":  issuerURL,
		"aud":  "api://auth-minecraft-services/multiplayer",
		"iat":  now.Unix(),
		"nbf":  now.Add(-60 * time.Second).Unix(),
		"exp":  exp.Unix(),
		"cpk":  clientPubKey,
		"xid":  id.XUID,
		"xname": id.DisplayName,
		"mid":  id.UUID,
		"pfid": id.PlayFabID,
	})
	if err != nil {
		return nil, "", err
	}
	return []string{link1, link2}, signedToken, nil
}

// ServeHTTP serves authorization.franchise.minecraft-services.net endpoints.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.ToLower(strings.TrimRight(r.URL.Path, "/"))
	switch path {
	case "/api/v1.0/session/start", "/api/v1.0/session/refresh", "/api/v1.0/session/renew":
		s.handleSessionStart(w, r)
	case "/api/v1.0/multiplayer/session/start":
		s.handleMultiplayerStart(w, r)
	case "/api/v1.0/account/linked":
		s.handleLinkedAccounts(w, r)
	case "/api/v1.0/keys":
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"publicKey": s.pubB64,
				"algorithm": "ES384",
				"issuer":    issuerURL,
			},
		})
	case "/api/v1.0/config/private":
		writeJSON(w, http.StatusOK, map[string]any{
			"result": map[string]any{
				"openpak": true,
			},
		})
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found", "path": r.URL.Path})
	}
}

func (s *Service) handleSessionStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		User struct {
			Token     string `json:"token"`
			TokenType string `json:"tokenType"`
		} `json:"user"`
		Device struct {
			ApplicationType string `json:"applicationType"`
			GameVersion     string `json:"gameVersion"`
			Platform        string `json:"platform"`
			PlayFabTitleID  string `json:"playFabTitleId"`
		} `json:"device"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in)

	var (
		id  *Identity
		err error
	)
	if tok := strings.TrimSpace(in.User.Token); tok != "" {
		switch strings.ToLower(strings.TrimSpace(in.User.TokenType)) {
		case "playfab", "":
			if s.verifier != nil {
				id, err = s.verifier.VerifyPlayFabEntity(r.Context(), tok)
			}
		case "xbox", "xbl":
			if s.verifier != nil {
				id, err = s.verifier.VerifyXBL(r.Context(), tok)
			}
		}
	}
	if id == nil {
		id, err = s.Authenticate(r)
	}
	if err != nil || id == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	mcTok, exp, err := s.IssueMCToken(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "signing_failed"})
		return
	}
	now := s.now().UTC()
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"authorizationHeader": "MCToken " + mcTok,
			"validUntil":          exp.Format(time.RFC3339),
			"issuedAt":            now.Format(time.RFC3339),
			"treatments":          []string{},
			"configurations": map[string]any{
				"minecraft": map[string]any{
					"id": "openpak",
					"parameters": map[string]any{
						"playfab_commerce_enabled": true,
					},
				},
			},
			"treatmentContext": "",
		},
	})
}

func (s *Service) handleMultiplayerStart(w http.ResponseWriter, r *http.Request) {
	id, err := s.Authenticate(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	var in struct {
		PublicKey string `json:"publicKey"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&in)
	chain, signedToken, err := s.IssueMultiplayerChain(id, in.PublicKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "signing_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"signedToken": signedToken,
			"chain":       chain,
		},
	})
}

func (s *Service) handleLinkedAccounts(w http.ResponseWriter, r *http.Request) {
	id, err := s.Authenticate(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	entry := map[string]any{
		"playFabId":   id.PlayFabID,
		"xuid":        id.XUID,
		"displayName": id.DisplayName,
	}
	if id.BaasUserID != "" {
		entry["nintendoAccountId"] = id.BaasUserID
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{
			"linkedAccounts": []map[string]any{entry},
		},
	})
}

func (s *Service) signES384(header, claims map[string]any) (string, error) {
	hb, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	cb, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(hb) + "." + base64.RawURLEncoding.EncodeToString(cb)
	sum := sha512.Sum384([]byte(signingInput))
	r, sv, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	var sig [96]byte
	r.FillBytes(sig[:48])
	sv.FillBytes(sig[48:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig[:]), nil
}

func deterministicUUID(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	sum[6] = (sum[6] & 0x0f) | 0x40
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(sum[0:4]),
		hex.EncodeToString(sum[4:6]),
		hex.EncodeToString(sum[6:8]),
		hex.EncodeToString(sum[8:10]),
		hex.EncodeToString(sum[10:16]),
	)
}

func deterministicXUID(accountID string) string {
	sum := sha256.Sum256([]byte("xuid:" + accountID))
	var v uint64
	for i := 0; i < 8; i++ {
		v = (v << 8) | uint64(sum[i])
	}
	// Standard XUID range starting at 2533274790395904 (0x0009000000000000).
	x := uint64(2533274790395904) + (v & 0x000000ffffffffff)
	return fmt.Sprintf("%d", x)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	b = append(b, '\n')
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
