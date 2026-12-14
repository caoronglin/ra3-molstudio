package main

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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ra3-molstudio/services/mol-core-go/internal/apiserver"
	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func signToken(t *testing.T, key *rsa.PrivateKey, alg, kid, iss, nonce string) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kid})
	now := time.Now()
	payload, _ := json.Marshal(map[string]any{
		"sub": "forgery-test", "iss": iss, "aud": "ra3-client", "nonce": nonce,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	signingInput := b64url(header) + "." + b64url(payload)
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signingInput + "." + b64url(sig)
}

func TestIDTokenForgeryRejectedAtHTTPCallback(t *testing.T) {
	trusted, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	attacker, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var idp *httptest.Server
	var currentToken string
	idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(auth.DiscoveryDoc{
				Issuer: idp.URL, AuthorizationEndpoint: idp.URL + "/authorize",
				TokenEndpoint: idp.URL + "/token", JWKSURI: idp.URL + "/jwks",
			})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
				"kty": "RSA", "kid": "trusted-key", "alg": "RS256", "use": "sig",
				"n": b64url(trusted.PublicKey.N.Bytes()),
				"e": b64url(big.NewInt(int64(trusted.PublicKey.E)).Bytes()),
			}}})
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]string{"id_token": currentToken, "access_token": "x"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()

	mgr := auth.NewManager(auth.OIDCConfig{Enabled: true, Issuer: idp.URL, ClientID: "ra3-client", SessionKey: "forgery-test-secret"})
	projects, _ := workspace.NewStore(t.TempDir())
	handler := apiserver.New(mgr, projects, []byte("ok"), "test").Handler()
	var transcript strings.Builder
	transcript.WriteString("ID Token forgery HTTP callback evidence\n")
	transcript.WriteString("endpoint: GET /api/v1/auth/oidc/callback?state=<fresh>&code=forged\n")

	cases := []struct {
		name  string
		token func(nonce string) string
	}{
		{"alg-none", func(nonce string) string {
			header := b64url([]byte(`{"alg":"none","typ":"JWT","kid":"trusted-key"}`))
			payload, _ := json.Marshal(map[string]any{"sub": "attacker", "iss": idp.URL, "aud": "ra3-client", "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix()})
			return header + "." + b64url(payload) + "."
		}},
		{"wrong-signature", func(nonce string) string {
			return signToken(t, attacker, "RS256", "trusted-key", idp.URL, nonce)
		}},
		{"wrong-issuer", func(nonce string) string {
			return signToken(t, trusted, "RS256", "trusted-key", "https://evil.example", nonce)
		}},
		{"unknown-kid", func(nonce string) string {
			return signToken(t, trusted, "RS256", "unknown-key", idp.URL, nonce)
		}},
	}
	for _, tc := range cases {
		authURL, state, err := mgr.BuildAuthorizeURL()
		if err != nil {
			t.Fatal(err)
		}
		nonce, _ := url.Parse(authURL)
		nonceValue := nonce.Query().Get("nonce")
		currentToken = tc.token(nonceValue)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=test-code", nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s: expected 401, got %d %s", tc.name, w.Code, w.Body.String())
		}
		transcript.WriteString(tc.name + ": HTTP 401 " + strings.TrimSpace(w.Body.String()) + "\n")
	}
	// A correctly signed control must succeed, proving the rejection is not a
	// blanket failure of the test IdP.
	authURL, state, _ := mgr.BuildAuthorizeURL()
	nonceValue := urlParseNonce(authURL)
	currentToken = signToken(t, trusted, "RS256", "trusted-key", idp.URL, nonceValue)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback?state="+url.QueryEscape(state)+"&code=test-code", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusFound {
		t.Fatalf("valid control token expected 302, got %d %s", w.Code, w.Body.String())
	}
	transcript.WriteString("valid-control: HTTP 302 (signature/iss/aud/nonce accepted)\n")

	evidenceDir := filepath.Join("..", "..", "..", "..", "evidence")
	if err := os.MkdirAll(evidenceDir, 0o755); err == nil {
		_ = os.WriteFile(filepath.Join(evidenceDir, "http_forged_id_tokens.txt"), []byte(transcript.String()), 0o644)
	}
	t.Logf("\n%s", transcript.String())
}

func urlParseNonce(raw string) string {
	u, _ := url.Parse(raw)
	return u.Query().Get("nonce")
}
