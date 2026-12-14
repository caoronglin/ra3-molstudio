package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OIDCConfig configures standard OpenID Connect 1.0 (Authorization Code + PKCE S256).
// When Enabled is false (e.g. local MyGo desktop), the app runs in zero-login local researcher mode.
type OIDCConfig struct {
	Enabled        bool   `json:"oidcEnabled"`
	Issuer         string `json:"issuer"`
	ClientID       string `json:"clientId"`
	ClientSecret   string `json:"-"`
	RedirectURI    string `json:"redirectUri"`
	Scopes         string `json:"scopes"`
	SessionKey     string `json:"-"`
	JWKSURI        string `json:"jwksUri,omitempty"`
	SecureCookie   bool   `json:"secureCookie"`
	SandboxEnabled bool   `json:"sandboxEnabled"`
}

// DiscoveryDoc represents the subset of /.well-known/openid-configuration needed for OIDC 1.0.
type DiscoveryDoc struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserinfoEndpoint      string `json:"userinfo_endpoint"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

// UserClaims represents standard OIDC 1.0 Core identity claims (no multi-tenant fields).
type UserClaims struct {
	Sub     string `json:"sub"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Picture string `json:"picture,omitempty"`
	Iss     string `json:"iss"`
	Aud     string `json:"aud"`
	Iat     int64  `json:"iat"`
	Exp     int64  `json:"exp"`
	Mode    string `json:"mode"` // "local" | "oidc" | "oidc-sandbox"
}

type pendingAuth struct {
	CodeVerifier string
	Nonce        string
	CreatedAt    time.Time
}

type Manager struct {
	mu      sync.RWMutex
	cfg     OIDCConfig
	disc    *DiscoveryDoc
	pending map[string]pendingAuth
	client  *http.Client

	jwksMu      sync.Mutex
	jwksKeys    map[string]jwkKey
	jwksFetched time.Time
	jwksLastURI string
}

const SessionCookieName = "ra3_oidc_session"

func NewManager(cfg OIDCConfig) *Manager {
	if strings.TrimSpace(cfg.Scopes) == "" {
		cfg.Scopes = "openid profile email"
	}
	if strings.TrimSpace(cfg.SessionKey) == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			panic("crypto/rand unavailable: " + err.Error())
		}
		cfg.SessionKey = base64.RawURLEncoding.EncodeToString(buf)
	}
	return &Manager{
		cfg:      cfg,
		pending:  make(map[string]pendingAuth),
		client:   &http.Client{Timeout: 12 * time.Second},
		jwksKeys: make(map[string]jwkKey),
	}
}

func (m *Manager) Config() OIDCConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

// LocalUser returns the built-in zero-login researcher identity for local desktop execution.
func LocalUser() UserClaims {
	now := time.Now().Unix()
	return UserClaims{
		Sub:   "local:researcher",
		Name:  "本地科研用户",
		Email: "local@molstudio.internal",
		Iss:   "ra3-molstudio-local",
		Aud:   "ra3-molstudio-desktop",
		Iat:   now,
		Exp:   now + 86400*365,
		Mode:  "local",
	}
}

func randomToken(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// PKCEChallenge computes RFC 7636 S256 code_challenge = BASE64URL(SHA256(verifier)).
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Discover fetches /.well-known/openid-configuration from the configured OIDC Issuer.
func (m *Manager) Discover() (*DiscoveryDoc, error) {
	m.mu.RLock()
	if m.disc != nil {
		d := *m.disc
		m.mu.RUnlock()
		return &d, nil
	}
	issuer := strings.TrimRight(strings.TrimSpace(m.cfg.Issuer), "/")
	m.mu.RUnlock()
	if issuer == "" {
		return nil, errors.New("oidc issuer is not configured")
	}
	resp, err := m.client.Get(issuer + "/.well-known/openid-configuration")
	if err != nil {
		return nil, fmt.Errorf("oidc discovery request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oidc discovery returned HTTP %d", resp.StatusCode)
	}
	var doc DiscoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid discovery json: %w", err)
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" {
		return nil, errors.New("discovery document missing required endpoints")
	}
	m.mu.Lock()
	m.disc = &doc
	m.mu.Unlock()
	return &doc, nil
}

// BuildAuthorizeURL creates an OIDC 1.0 Authorization Code + PKCE S256 redirect URL.
func (m *Manager) BuildAuthorizeURL() (authURL string, state string, err error) {
	doc, err := m.Discover()
	if err != nil {
		return "", "", err
	}
	state = randomToken(24)
	nonce := randomToken(24)
	verifier := randomToken(32)
	challenge := PKCEChallenge(verifier)

	m.mu.Lock()
	// Prune expired pending states (> 15 min)
	cutoff := time.Now().Add(-15 * time.Minute)
	for k, v := range m.pending {
		if v.CreatedAt.Before(cutoff) {
			delete(m.pending, k)
		}
	}
	m.pending[state] = pendingAuth{CodeVerifier: verifier, Nonce: nonce, CreatedAt: time.Now()}
	cfg := m.cfg
	m.mu.Unlock()

	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", cfg.RedirectURI)
	q.Set("scope", cfg.Scopes)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	return doc.AuthorizationEndpoint + "?" + q.Encode(), state, nil
}

// ExchangeCode verifies state, exchanges the authorization code using PKCE code_verifier, and validates ID Token claims.
func (m *Manager) ExchangeCode(state, code string) (UserClaims, error) {
	m.mu.Lock()
	pend, ok := m.pending[state]
	if ok {
		delete(m.pending, state)
	}
	cfg := m.cfg
	m.mu.Unlock()
	if !ok {
		return UserClaims{}, errors.New("invalid or expired OIDC state")
	}
	doc, err := m.Discover()
	if err != nil {
		return UserClaims{}, err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", cfg.RedirectURI)
	form.Set("client_id", cfg.ClientID)
	form.Set("code_verifier", pend.CodeVerifier)
	if cfg.ClientSecret != "" {
		form.Set("client_secret", cfg.ClientSecret)
	}
	resp, err := m.client.PostForm(doc.TokenEndpoint, form)
	if err != nil {
		return UserClaims{}, fmt.Errorf("token exchange failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return UserClaims{}, fmt.Errorf("token endpoint returned HTTP %d", resp.StatusCode)
	}
	var tokResp struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&tokResp); err != nil {
		return UserClaims{}, err
	}
	if tokResp.IDToken == "" {
		return UserClaims{}, errors.New("missing id_token in token response")
	}
	expectedIssuer := strings.TrimRight(strings.TrimSpace(doc.Issuer), "/")
	if expectedIssuer == "" {
		expectedIssuer = strings.TrimRight(strings.TrimSpace(cfg.Issuer), "/")
	}
	jwksURI := doc.JWKSURI
	if strings.TrimSpace(cfg.JWKSURI) != "" {
		jwksURI = cfg.JWKSURI
	}
	claims, err := m.verifyIDTokenAt(tokResp.IDToken, expectedIssuer, cfg.ClientID, pend.Nonce, jwksURI)
	if err != nil {
		return UserClaims{}, err
	}
	if claims.Sub == "" {
		return UserClaims{}, errors.New("id_token missing sub claim")
	}
	claims.Mode = "oidc"
	return claims, nil
}

// VerifyIDToken validates signature, alg/kid allowlist, issuer, audience,
// expiration and nonce using the issuer's JWKS. It is safe to call directly
// from tests and custom grant flows.
func (m *Manager) VerifyIDToken(idToken, expectedNonce string) (UserClaims, error) {
	cfg := m.Config()
	doc, err := m.Discover()
	if err != nil {
		return UserClaims{}, err
	}
	issuer := strings.TrimRight(strings.TrimSpace(doc.Issuer), "/")
	if issuer == "" {
		issuer = strings.TrimRight(strings.TrimSpace(cfg.Issuer), "/")
	}
	return m.verifyIDTokenAt(idToken, issuer, cfg.ClientID, expectedNonce, doc.JWKSURI)
}

type idTokenPayload struct {
	Sub     string `json:"sub"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Picture string `json:"picture"`
	Iss     string `json:"iss"`
	Aud     any    `json:"aud"`
	Iat     int64  `json:"iat"`
	Exp     int64  `json:"exp"`
	Nonce   string `json:"nonce"`
}

func decodeIDTokenPayload(idToken string) (header map[string]any, payload idTokenPayload, signingInput, signature string, err error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return nil, payload, "", "", errors.New("malformed JWT id_token")
	}
	headerRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, payload, "", "", fmt.Errorf("decode id_token header: %w", err)
	}
	if err := json.Unmarshal(headerRaw, &header); err != nil {
		return nil, payload, "", "", fmt.Errorf("parse id_token header: %w", err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, payload, "", "", fmt.Errorf("decode id_token payload: %w", err)
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, payload, "", "", fmt.Errorf("parse id_token payload: %w", err)
	}
	return header, payload, parts[0] + "." + parts[1], parts[2], nil
}

// ParseIDTokenClaims decodes but DOES NOT verify an ID token. Callers handling
// authentication must use VerifyIDToken / ExchangeCode instead.
func ParseIDTokenClaims(idToken string) (UserClaims, string, error) {
	_, payload, _, _, err := decodeIDTokenPayload(idToken)
	if err != nil {
		return UserClaims{}, "", err
	}
	audStr := primaryAudience(payload.Aud)
	if payload.Name == "" {
		payload.Name = payload.Email
	}
	return UserClaims{
		Sub:     payload.Sub,
		Name:    payload.Name,
		Email:   payload.Email,
		Picture: payload.Picture,
		Iss:     payload.Iss,
		Aud:     audStr,
		Iat:     payload.Iat,
		Exp:     payload.Exp,
	}, payload.Nonce, nil
}

func audiences(aud any) []string {
	switch v := aud.(type) {
	case string:
		return []string{v}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return v
	default:
		return nil
	}
}

func primaryAudience(aud any) string {
	all := audiences(aud)
	if len(all) > 0 {
		return all[0]
	}
	return ""
}

func (m *Manager) verifyIDTokenAt(idToken, expectedIssuer, clientID, expectedNonce, jwksURI string) (UserClaims, error) {
	header, payload, signingInput, sigB64, err := decodeIDTokenPayload(idToken)
	if err != nil {
		return UserClaims{}, err
	}
	alg, _ := header["alg"].(string)
	kid, _ := header["kid"].(string)
	if alg != "RS256" && alg != "ES256" {
		return UserClaims{}, fmt.Errorf("id_token alg %q is not allowed (want RS256 or ES256)", alg)
	}
	if strings.TrimSpace(kid) == "" {
		return UserClaims{}, errors.New("id_token header missing kid")
	}
	if payload.Iss == "" || strings.TrimRight(payload.Iss, "/") != strings.TrimRight(expectedIssuer, "/") {
		return UserClaims{}, fmt.Errorf("id_token issuer mismatch: got %q want %q", payload.Iss, expectedIssuer)
	}
	if payload.Exp == 0 {
		return UserClaims{}, errors.New("id_token missing exp")
	}
	now := time.Now().Unix()
	if now > payload.Exp+30 { // 30s clock-skew leeway
		return UserClaims{}, errors.New("id_token expired")
	}
	if payload.Iat > now+300 {
		return UserClaims{}, errors.New("id_token issued in the future")
	}
	aud := audiences(payload.Aud)
	if clientID != "" {
		found := false
		for _, a := range aud {
			if a == clientID {
				found = true
				break
			}
		}
		if !found {
			return UserClaims{}, errors.New("id_token audience mismatch")
		}
	} else if len(aud) == 0 {
		return UserClaims{}, errors.New("id_token missing aud")
	}
	if expectedNonce != "" {
		if payload.Nonce == "" {
			return UserClaims{}, errors.New("id_token missing nonce")
		}
		if subtle.ConstantTimeCompare([]byte(payload.Nonce), []byte(expectedNonce)) != 1 {
			return UserClaims{}, errors.New("id_token nonce mismatch")
		}
	}
	if strings.TrimSpace(jwksURI) == "" {
		return UserClaims{}, errors.New("OIDC discovery document has no jwks_uri")
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil {
		return UserClaims{}, errors.New("id_token signature is not valid base64url")
	}
	key, err := m.lookupJWK(jwksURI, kid, false)
	if err != nil {
		return UserClaims{}, err
	}
	sum := sha256.Sum256([]byte(signingInput))
	switch alg {
	case "RS256":
		rsaKey, ok := key.public.(*rsa.PublicKey)
		if !ok {
			return UserClaims{}, errors.New("JWK kid is not an RSA key")
		}
		if err := rsa.VerifyPKCS1v15(rsaKey, crypto.SHA256, sum[:], sig); err != nil {
			// A rotated key may have been published after the cache fetch.
			if refreshed, refreshErr := m.lookupJWK(jwksURI, kid, true); refreshErr == nil {
				if rsaKey, ok := refreshed.public.(*rsa.PublicKey); ok {
					if err2 := rsa.VerifyPKCS1v15(rsaKey, crypto.SHA256, sum[:], sig); err2 == nil {
						goto verified
					}
				}
			}
			return UserClaims{}, errors.New("id_token RSA signature verification failed")
		}
	case "ES256":
		ecKey, ok := key.public.(*ecdsa.PublicKey)
		if !ok {
			return UserClaims{}, errors.New("JWK kid is not an EC P-256 key")
		}
		if len(sig) != 64 {
			return UserClaims{}, errors.New("ES256 signature must be 64 raw bytes")
		}
		r := new(big.Int).SetBytes(sig[:32])
		s := new(big.Int).SetBytes(sig[32:])
		if !ecdsa.Verify(ecKey, sum[:], r, s) {
			if refreshed, refreshErr := m.lookupJWK(jwksURI, kid, true); refreshErr == nil {
				if ecKey, ok := refreshed.public.(*ecdsa.PublicKey); ok {
					if ecdsa.Verify(ecKey, sum[:], r, s) {
						goto verified
					}
				}
			}
			return UserClaims{}, errors.New("id_token ECDSA signature verification failed")
		}
	}
verified:
	if payload.Name == "" {
		payload.Name = payload.Email
	}
	return UserClaims{
		Sub:     payload.Sub,
		Name:    payload.Name,
		Email:   payload.Email,
		Picture: payload.Picture,
		Iss:     payload.Iss,
		Aud:     primaryAudience(payload.Aud),
		Iat:     payload.Iat,
		Exp:     payload.Exp,
	}, nil
}

type jwkKey struct {
	kid    string
	alg    string
	public any
}

type jwksDocument struct {
	Keys []struct {
		Kty string `json:"kty"`
		Kid string `json:"kid"`
		Use string `json:"use"`
		Alg string `json:"alg"`
		N   string `json:"n"`
		E   string `json:"e"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
	} `json:"keys"`
}

func (m *Manager) lookupJWK(jwksURI, kid string, forceRefresh bool) (jwkKey, error) {
	m.jwksMu.Lock()
	defer m.jwksMu.Unlock()
	if !forceRefresh && m.jwksLastURI == jwksURI && time.Since(m.jwksFetched) < time.Hour {
		if k, ok := m.jwksKeys[kid]; ok {
			return k, nil
		}
	}
	resp, err := m.client.Get(jwksURI)
	if err != nil {
		return jwkKey{}, fmt.Errorf("fetch JWKS: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return jwkKey{}, fmt.Errorf("JWKS endpoint returned HTTP %d", resp.StatusCode)
	}
	var doc jwksDocument
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return jwkKey{}, fmt.Errorf("parse JWKS: %w", err)
	}
	keys := make(map[string]jwkKey, len(doc.Keys))
	for _, jwk := range doc.Keys {
		if jwk.Kid == "" {
			continue
		}
		switch jwk.Kty {
		case "RSA":
			nBytes, errN := base64.RawURLEncoding.DecodeString(jwk.N)
			eBytes, errE := base64.RawURLEncoding.DecodeString(jwk.E)
			if errN != nil || errE != nil || len(eBytes) == 0 {
				continue
			}
			e := 0
			for _, b := range eBytes {
				e = e<<8 + int(b)
			}
			if e <= 0 {
				continue
			}
			keys[jwk.Kid] = jwkKey{kid: jwk.Kid, alg: jwk.Alg, public: &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}}
		case "EC":
			if jwk.Crv != "P-256" {
				continue
			}
			xB, errX := base64.RawURLEncoding.DecodeString(jwk.X)
			yB, errY := base64.RawURLEncoding.DecodeString(jwk.Y)
			if errX != nil || errY != nil {
				continue
			}
			pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(xB), Y: new(big.Int).SetBytes(yB)}
			if !elliptic.P256().IsOnCurve(pub.X, pub.Y) {
				continue
			}
			keys[jwk.Kid] = jwkKey{kid: jwk.Kid, alg: jwk.Alg, public: pub}
		}
	}
	m.jwksKeys = keys
	m.jwksFetched = time.Now()
	m.jwksLastURI = jwksURI
	k, ok := keys[kid]
	if !ok {
		return jwkKey{}, fmt.Errorf("id_token kid %q not found in JWKS", kid)
	}
	return k, nil
}

// SignSession signs an OIDC UserClaims payload as a compact HS256 JWT for HttpOnly session cookies.
func (m *Manager) SignSession(claims UserClaims) (string, error) {
	now := time.Now().Unix()
	if claims.Iat == 0 {
		claims.Iat = now
	}
	if claims.Exp == 0 {
		claims.Exp = now + 86400*7
	}
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	bodyBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(bodyBytes)
	signing := hdr + "." + body
	mac := hmac.New(sha256.New, []byte(m.cfg.SessionKey))
	if _, err := mac.Write([]byte(signing)); err != nil {
		panic("HMAC write failed: " + err.Error())
	}
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signing + "." + sig, nil
}

// VerifySession validates the HS256 signature and expiration of a session token.
func (m *Manager) VerifySession(token string) (UserClaims, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return UserClaims{}, errors.New("invalid session token")
	}
	signing := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(m.cfg.SessionKey))
	if _, err := mac.Write([]byte(signing)); err != nil {
		panic("HMAC write failed: " + err.Error())
	}
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(parts[2])) {
		return UserClaims{}, errors.New("invalid session signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return UserClaims{}, err
	}
	var c UserClaims
	if err := json.Unmarshal(raw, &c); err != nil {
		return UserClaims{}, err
	}
	if c.Exp > 0 && time.Now().Unix() > c.Exp {
		return UserClaims{}, errors.New("session expired")
	}
	return c, nil
}

// ResolveRequest extracts the authenticated OIDC user from cookie or Authorization: Bearer header.
// When OIDC is disabled (local desktop), it immediately returns LocalUser().
func (m *Manager) ResolveRequest(r *http.Request) (UserClaims, bool) {
	if !m.cfg.Enabled {
		return LocalUser(), true
	}
	if ck, err := r.Cookie(SessionCookieName); err == nil && ck.Value != "" {
		if c, err := m.VerifySession(ck.Value); err == nil {
			return c, true
		}
	}
	authz := r.Header.Get("Authorization")
	if strings.HasPrefix(authz, "Bearer ") {
		if c, err := m.VerifySession(strings.TrimPrefix(authz, "Bearer ")); err == nil {
			return c, true
		}
	}
	return UserClaims{}, false
}

// IssueSandboxUser mints a standard OIDC claims session for local/demo SSO testing when no external IdP is configured.
func (m *Manager) IssueSandboxUser(email, name string) (UserClaims, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		email = "researcher@nwafu.edu.cn"
	}
	if strings.TrimSpace(name) == "" {
		name = strings.Split(email, "@")[0]
	}
	sum := sha256.Sum256([]byte("oidc-sandbox:" + email))
	now := time.Now().Unix()
	claims := UserClaims{
		Sub:   "oidc_" + base64.RawURLEncoding.EncodeToString(sum[:9]),
		Name:  name,
		Email: email,
		Iss:   "ra3-molstudio-oidc-sandbox",
		Aud:   "ra3-molstudio-web",
		Iat:   now,
		Exp:   now + 86400*7,
		Mode:  "oidc-sandbox",
	}
	tok, err := m.SignSession(claims)
	return claims, tok, err
}
