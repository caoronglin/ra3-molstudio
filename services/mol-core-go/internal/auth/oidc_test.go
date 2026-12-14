package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func signRS256(t *testing.T, kid string, claims map[string]any, key *rsa.PrivateKey) string {
	t.Helper()
	header := map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid}
	hb, _ := json.Marshal(header)
	pb, _ := json.Marshal(claims)
	signingInput := b64(hb) + "." + b64(pb)
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatalf("sign JWT: %v", err)
	}
	return signingInput + "." + b64(sig)
}

func jwksHandler(pub *rsa.PublicKey) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n := b64(pub.N.Bytes())
		eBytes := big.NewInt(int64(pub.E)).Bytes()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "test-key",
				"n": n, "e": b64(eBytes),
			}},
		})
	}
}

func TestOIDCDiscoveryPKCEAndTokenExchange(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var capturedChallenge string
	var capturedNonce string

	var idp *httptest.Server
	idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(DiscoveryDoc{
				Issuer:                idp.URL,
				AuthorizationEndpoint: idp.URL + "/authorize",
				TokenEndpoint:         idp.URL + "/token",
				EndSessionEndpoint:    idp.URL + "/logout",
				JWKSURI:               idp.URL + "/jwks",
			})
		case "/jwks":
			jwksHandler(&key.PublicKey)(w, r)
		case "/token":
			_ = r.ParseForm()
			verifier := r.FormValue("code_verifier")
			if PKCEChallenge(verifier) != capturedChallenge {
				http.Error(w, "pkce mismatch", http.StatusBadRequest)
				return
			}
			now := time.Now()
			claims := map[string]any{
				"sub":   "oidc_sub_2024014209",
				"name":  "曹荣麟",
				"email": "cao@nwafu.edu.cn",
				"iss":   idp.URL,
				"aud":   []string{"ra3-client", "other-client"},
				"nonce": capturedNonce,
				"iat":   now.Unix(),
				"exp":   now.Add(time.Hour).Unix(),
			}
			idTok := signRS256(t, "test-key", claims, key)
			_ = json.NewEncoder(w).Encode(map[string]string{"id_token": idTok, "access_token": "acc_123"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()

	mgr := NewManager(OIDCConfig{
		Enabled:     true,
		Issuer:      idp.URL,
		ClientID:    "ra3-client",
		RedirectURI: "http://localhost:8080/api/v1/auth/oidc/callback",
		SessionKey:  "test-oidc-session-secret",
	})

	authURL, state, err := mgr.BuildAuthorizeURL()
	if err != nil {
		t.Fatalf("BuildAuthorizeURL failed: %v", err)
	}
	u, _ := url.Parse(authURL)
	capturedChallenge = u.Query().Get("code_challenge")
	capturedNonce = u.Query().Get("nonce")
	if u.Query().Get("code_challenge_method") != "S256" || capturedChallenge == "" {
		t.Fatalf("missing PKCE S256 challenge in %s", authURL)
	}

	claims, err := mgr.ExchangeCode(state, "auth_code_xyz")
	if err != nil {
		t.Fatalf("ExchangeCode failed: %v", err)
	}
	if claims.Sub != "oidc_sub_2024014209" || claims.Email != "cao@nwafu.edu.cn" {
		t.Fatalf("unexpected OIDC claims: %+v", claims)
	}

	tok, err := mgr.SignSession(claims)
	if err != nil {
		t.Fatalf("SignSession failed: %v", err)
	}
	verified, err := mgr.VerifySession(tok)
	if err != nil || verified.Sub != claims.Sub {
		t.Fatalf("VerifySession failed: %v %+v", err, verified)
	}
}

func TestIDTokenRejectsForgedSignature(t *testing.T) {
	trustedKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	attackerKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(jwksHandler(&trustedKey.PublicKey))
	defer jwks.Close()
	mgr := NewManager(OIDCConfig{Enabled: true, Issuer: "https://issuer.example", ClientID: "ra3-client"})
	now := time.Now()
	goodClaims := map[string]any{
		"sub": "user-1", "iss": "https://issuer.example", "aud": "ra3-client",
		"nonce": "n-1", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	valid := signRS256(t, "test-key", goodClaims, trustedKey)
	if _, err := mgr.verifyIDTokenAt(valid, "https://issuer.example", "ra3-client", "n-1", jwks.URL); err != nil {
		t.Fatalf("valid control token rejected: %v", err)
	}

	// alg:none must be rejected before any signature verification.
	nonePayload, _ := json.Marshal(goodClaims)
	algNone := b64([]byte(`{"alg":"none","typ":"JWT","kid":"test-key"}`)) + "." + b64(nonePayload) + "."

	wrongSignature := signRS256(t, "test-key", goodClaims, attackerKey)
	wrongIssuerClaims := map[string]any{
		"sub": "user-1", "iss": "https://evil.example", "aud": "ra3-client",
		"nonce": "n-1", "exp": now.Add(time.Hour).Unix(),
	}
	wrongIssuer := signRS256(t, "test-key", wrongIssuerClaims, trustedKey)
	wrongAudClaims := map[string]any{
		"sub": "user-1", "iss": "https://issuer.example", "aud": "other-client",
		"nonce": "n-1", "exp": now.Add(time.Hour).Unix(),
	}
	wrongAud := signRS256(t, "test-key", wrongAudClaims, trustedKey)
	unknownKID := signRS256(t, "unknown-key", goodClaims, trustedKey)

	cases := map[string]string{
		"alg-none":        algNone,
		"wrong-signature": wrongSignature,
		"wrong-issuer":    wrongIssuer,
		"wrong-audience":  wrongAud,
		"unknown-kid":     unknownKID,
		"malformed":       "not-a-jwt",
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if claims, err := mgr.verifyIDTokenAt(token, "https://issuer.example", "ra3-client", "n-1", jwks.URL); err == nil {
				t.Fatalf("forged/invalid token accepted: %+v", claims)
			}
		})
	}
}
