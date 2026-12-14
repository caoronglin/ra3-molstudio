package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"ra3-molstudio/services/mol-core-go/internal/apiserver"
	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/version"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

//go:embed web/index.html
var embeddedUI []byte

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dataDir := flag.String("data-dir", filepath.Join(os.TempDir(), "ra3-molstudio-data"), "Persistent project data directory")
	oidcIssuer := flag.String("oidc-issuer", os.Getenv("OIDC_ISSUER"), "OIDC 1.0 Issuer URL; empty disables external OIDC")
	oidcClientID := flag.String("oidc-client-id", os.Getenv("OIDC_CLIENT_ID"), "OIDC Client ID")
	oidcClientSecret := flag.String("oidc-client-secret", os.Getenv("OIDC_CLIENT_SECRET"), "OIDC Client Secret")
	oidcRedirectURI := flag.String("oidc-redirect-uri", os.Getenv("OIDC_REDIRECT_URI"), "OIDC Redirect URI (e.g. https://host/api/v1/auth/oidc/callback)")
	oidcJWKSURI := flag.String("oidc-jwks-uri", os.Getenv("OIDC_JWKS_URI"), "Optional explicit JWKS URI; normally discovered from the issuer")
	sessionSecret := flag.String("session-secret", os.Getenv("SESSION_SECRET"), "Session signing key")
	enableSandbox := flag.Bool("enable-sandbox", false, "Explicitly enable the insecure OIDC sandbox login; loopback only")
	secureCookie := flag.Bool("secure-cookie", os.Getenv("SECURE_COOKIE") == "1" || os.Getenv("SECURE_COOKIE") == "true", "Set Secure on session cookies (also enabled for TLS/X-Forwarded-Proto=https)")
	tlsCert := flag.String("tls-cert", os.Getenv("TLS_CERT_FILE"), "Optional TLS certificate PEM; must be set together with -tls-key")
	tlsKey := flag.String("tls-key", os.Getenv("TLS_KEY_FILE"), "Optional TLS private-key PEM; must be set together with -tls-cert")
	corsOrigins := flag.String("cors-origins", os.Getenv("CORS_ALLOWED_ORIGINS"), "Comma-separated allowed CORS origins (loopback HTTP and file:// are handled separately)")
	disableFileOrigin := flag.Bool("disable-file-origin", false, "Reject CORS requests from file:// pages (Origin: null)")
	flag.Parse()

	if (*tlsCert == "") != (*tlsKey == "") {
		log.Fatal("-tls-cert and -tls-key must be provided together")
	}
	if *enableSandbox && strings.TrimSpace(*oidcIssuer) == "" && !isLoopbackListenAddr(*addr) {
		log.Fatalf("refusing to start OIDC sandbox on non-loopback address %q; bind 127.0.0.1 or configure -oidc-issuer", *addr)
	}

	projects, err := workspace.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("init project store failed: %v", err)
	}
	authMgr := auth.NewManager(auth.OIDCConfig{
		Enabled:        true,
		Issuer:         *oidcIssuer,
		ClientID:       *oidcClientID,
		ClientSecret:   *oidcClientSecret,
		RedirectURI:    *oidcRedirectURI,
		SessionKey:     *sessionSecret,
		JWKSURI:        *oidcJWKSURI,
		SecureCookie:   *secureCookie,
		SandboxEnabled: *enableSandbox,
	})

	srv := apiserver.New(authMgr, projects, embeddedUI, "headless-oidc-web")
	if strings.TrimSpace(*corsOrigins) != "" {
		srv.SetAllowedOrigins(strings.Split(*corsOrigins, ","))
	}
	srv.SetFileOriginAllowed(!*disableFileOrigin)

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s failed: %v", *addr, err)
	}
	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	log.Printf("RA3·MolStudio %s listening on %s (docs: /docs, mcp: /mcp, sandbox: %v)",
		version.String, ln.Addr().String(), *enableSandbox && *oidcIssuer == "")
	serveErr := make(chan error, 1)
	go func() {
		var err error
		if *tlsCert != "" {
			err = httpServer.ServeTLS(ln, *tlsCert, *tlsKey)
		} else {
			err = httpServer.Serve(ln)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
		close(serveErr)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	if err := waitForGracefulShutdown(httpServer, sigCh, serveErr); err != nil {
		log.Fatal(err)
	}
	log.Printf("shutdown complete")
}

// waitForGracefulShutdown waits for a signal or serve error. On signal it gives
// in-flight requests up to 4 seconds to finish before forcing Close.
func waitForGracefulShutdown(httpServer *http.Server, sigCh <-chan os.Signal, serveErr <-chan error) error {
	select {
	case sig := <-sigCh:
		log.Printf("received %s; shutting down gracefully", sig)
	case err := <-serveErr:
		return err
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		if closeErr := httpServer.Close(); closeErr != nil {
			return fmt.Errorf("graceful shutdown: %w (close error: %v)", err, closeErr)
		}
		return fmt.Errorf("graceful shutdown did not finish: %w", err)
	}
	return nil
}

// isLoopbackListenAddr reports whether addr can only accept local connections.
// An empty host (":8080") or wildcard host is treated as non-loopback.
func isLoopbackListenAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
