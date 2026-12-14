package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionResolveAndSandboxDefaults(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	localMgr := NewManager(OIDCConfig{Enabled: false})
	if u, ok := localMgr.ResolveRequest(req); !ok || u.Sub != LocalUser().Sub {
		t.Fatalf("desktop local mode should resolve LocalUser: %+v %v", u, ok)
	}
	mgr := NewManager(OIDCConfig{Enabled: true, SessionKey: "resolve-secret", SandboxEnabled: true})
	if _, ok := mgr.ResolveRequest(req); ok {
		t.Fatal("request without session must be anonymous")
	}
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "bad"})
	if _, ok := mgr.ResolveRequest(req); ok {
		t.Fatal("bad cookie must be rejected")
	}
	tok, err := mgr.SignSession(UserClaims{Sub: "alice", Exp: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	if u, ok := mgr.ResolveRequest(req); !ok || u.Sub != "alice" {
		t.Fatalf("bearer session not resolved: %+v %v", u, ok)
	}
	claims, sandboxTok, err := mgr.IssueSandboxUser("", "")
	if err != nil || sandboxTok == "" || claims.Email == "" || claims.Mode != "oidc-sandbox" {
		t.Fatalf("sandbox defaults failed: %+v err=%v", claims, err)
	}
	if cfg := mgr.Config(); !cfg.SandboxEnabled {
		t.Fatal("Config must expose sandbox flag")
	}
}

func TestParseIDTokenClaimsIsExplicitlyDecodeOnly(t *testing.T) {
	header := b64([]byte(`{"alg":"none"}`))
	payload := b64([]byte(`{"sub":"u1","email":"u@example.org","iss":"i","aud":"a","exp":123}`))
	claims, nonce, err := ParseIDTokenClaims(header + "." + payload + ".sig")
	if err != nil || claims.Sub != "u1" || claims.Name != "u@example.org" || nonce != "" {
		t.Fatalf("decode-only claims mismatch: %+v nonce=%q err=%v", claims, nonce, err)
	}
	if _, _, err := ParseIDTokenClaims("bad"); err == nil {
		t.Fatal("malformed JWT should fail")
	}
}

func TestES256JWKSVerification(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var idp *httptest.Server
	idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(DiscoveryDoc{Issuer: idp.URL, AuthorizationEndpoint: idp.URL + "/a", TokenEndpoint: idp.URL + "/t", JWKSURI: idp.URL + "/jwks"})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
				"kty": "EC", "crv": "P-256", "kid": "ec-key", "alg": "ES256", "use": "sig",
				"x": b64(key.PublicKey.X.Bytes()), "y": b64(key.PublicKey.Y.Bytes()),
			}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()
	mgr := NewManager(OIDCConfig{Enabled: true, Issuer: idp.URL, ClientID: "ra3-client"})
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": "ec-key", "typ": "JWT"})
	now := time.Now()
	payload, _ := json.Marshal(map[string]any{
		"sub": "ec-user", "iss": idp.URL, "aud": "ra3-client", "nonce": "n-ec",
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	signingInput := b64(header) + "." + b64(payload)
	sum := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	token := signingInput + "." + b64(sig)
	claims, err := mgr.VerifyIDToken(token, "n-ec")
	if err != nil || claims.Sub != "ec-user" {
		t.Fatalf("ES256 valid token rejected: %+v %v", claims, err)
	}
	bad := append([]byte(nil), sig...)
	bad[0] ^= 0xff
	badToken := signingInput + "." + b64(bad)
	if _, err := mgr.VerifyIDToken(badToken, "n-ec"); err == nil {
		t.Fatal("tampered ES256 signature accepted")
	}
	if _, err := mgr.verifyIDTokenAt(token, idp.URL, "ra3-client", "wrong-nonce", idp.URL+"/jwks"); err == nil {
		t.Fatal("nonce mismatch accepted")
	}
	_ = big.NewInt
}
