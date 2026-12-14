package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"
	"time"

	"ra3-molstudio/services/mol-core-go/internal/apiserver"
	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

func TestEndToEndOIDCHTTPAPI(t *testing.T) {
	projects, err := workspace.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	authMgr := auth.NewManager(auth.OIDCConfig{Enabled: true, SessionKey: "e2e-test-secret", SandboxEnabled: true})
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
		Authenticated bool            `json:"authenticated"`
		Token         string          `json:"token"`
		User          auth.UserClaims `json:"user"`
	}
	_ = json.Unmarshal(wLogin.Body.Bytes(), &lr)
	if !lr.Authenticated || lr.Token != "" || lr.User.Email != "cao@nwafu.edu.cn" {
		t.Fatalf("invalid login response (token must not be returned in body): %+v", lr)
	}
	cookies := wLogin.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, ck := range cookies {
		if ck.Name == auth.SessionCookieName {
			sessionCookie = ck
		}
	}
	if sessionCookie == nil || sessionCookie.Value == "" || !sessionCookie.HttpOnly {
		t.Fatalf("missing HttpOnly session cookie: %+v", cookies)
	}

	// 3. Create project with Bearer OIDC session
	wProj := httptest.NewRecorder()
	reqProj := httptest.NewRequest(http.MethodPost, "/api/v1/projects", bytes.NewBufferString(`{"name":"ZmRA3_v9_Test","visibility":"private"}`))
	reqProj.AddCookie(sessionCookie)
	h.ServeHTTP(wProj, reqProj)
	if wProj.Code != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", wProj.Code, wProj.Body.String())
	}
}

func TestIsLoopbackListenAddr(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:8080": true,
		"localhost:8080": true,
		"[::1]:8080":     true,
		":8080":          false,
		"0.0.0.0:8080":   false,
		"192.168.1.2:80": false,
		"not-an-addr":    false,
	}
	for addr, want := range cases {
		if got := isLoopbackListenAddr(addr); got != want {
			t.Errorf("isLoopbackListenAddr(%q)=%v want %v", addr, got, want)
		}
	}
}

func TestGracefulShutdownCompletesInflightRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("finished"))
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
		close(serveErr)
	}()
	type result struct {
		status int
		err    error
	}
	reqDone := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/slow")
		if err != nil {
			reqDone <- result{err: err}
			return
		}
		defer resp.Body.Close()
		_, _ = io.ReadAll(resp.Body)
		reqDone <- result{status: resp.StatusCode}
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("slow handler did not start")
	}
	sigCh := make(chan os.Signal, 1)
	sigCh <- syscall.SIGTERM
	shutdownDone := make(chan error, 1)
	start := time.Now()
	go func() { shutdownDone <- waitForGracefulShutdown(srv, sigCh, serveErr) }()
	time.Sleep(100 * time.Millisecond)
	close(release)
	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Fatalf("graceful shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not complete within 5s")
	}
	res := <-reqDone
	if res.err != nil || res.status != 200 {
		t.Fatalf("in-flight request failed: %+v", res)
	}
	t.Logf("PASS SIGTERM-style shutdown completed in %s and in-flight request returned HTTP 200", time.Since(start).Round(time.Millisecond))
}
