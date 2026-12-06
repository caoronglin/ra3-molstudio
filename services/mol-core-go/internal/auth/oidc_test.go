package auth

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestOIDCDiscoveryPKCEAndTokenExchange(t *testing.T) {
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
			})
		case "/token":
			_ = r.ParseForm()
			verifier := r.FormValue("code_verifier")
			if PKCEChallenge(verifier) != capturedChallenge {
				http.Error(w, "pkce mismatch", http.StatusBadRequest)
				return
			}
			hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
			payload, _ := json.Marshal(map[string]any{
				"sub":   "oidc_sub_2024014209",
				"name":  "曹荣麟",
				"email": "cao@nwafu.edu.cn",
				"iss":   idp.URL,
				"aud":   "ra3-client",
				"nonce": capturedNonce,
				"iat":   time.Now().Unix(),
				"exp":   time.Now().Add(time.Hour).Unix(),
			})
			idTok := hdr + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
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
