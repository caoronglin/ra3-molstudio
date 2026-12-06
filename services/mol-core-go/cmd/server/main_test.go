package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ra3-molstudio/services/mol-core-go/internal/apiserver"
	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

func TestEndToEndOIDCHTTPAPI(t *testing.T) {
	projects, err := workspace.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	authMgr := auth.NewManager(auth.OIDCConfig{Enabled: true, SessionKey: "e2e-test-secret"})
	h := apiserver.New(authMgr, projects, []byte("<html>ok</html>"), "test-oidc").Handler()

	// 1. Health & Docs
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("health failed: %d", w.Code)
	}
	wDocs := httptest.NewRecorder()
	h.ServeHTTP(wDocs, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if wDocs.Code != http.StatusOK || wDocs.Body.Len() < 100 {
		t.Fatalf("docs route failed: %d", wDocs.Code)
	}

	// 2. OIDC Sandbox Login + Project Creation
	wLogin := httptest.NewRecorder()
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/oidc/dev-login", bytes.NewBufferString(`{"email":"cao@nwafu.edu.cn","name":"曹荣麟"}`))
	h.ServeHTTP(wLogin, reqLogin)
	if wLogin.Code != http.StatusOK {
		t.Fatalf("oidc dev-login failed: %d %s", wLogin.Code, wLogin.Body.String())
	}
	var lr struct {
		Token string          `json:"token"`
		User  auth.UserClaims `json:"user"`
	}
	_ = json.Unmarshal(wLogin.Body.Bytes(), &lr)
	if lr.Token == "" || lr.User.Email != "cao@nwafu.edu.cn" {
		t.Fatalf("invalid login response: %+v", lr)
	}

	// 3. Create project with Bearer OIDC session
	wProj := httptest.NewRecorder()
	reqProj := httptest.NewRequest(http.MethodPost, "/api/v1/projects", bytes.NewBufferString(`{"name":"ZmRA3_v9_Test","visibility":"private"}`))
	reqProj.Header.Set("Authorization", "Bearer "+lr.Token)
	h.ServeHTTP(wProj, reqProj)
	if wProj.Code != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", wProj.Code, wProj.Body.String())
	}
}
