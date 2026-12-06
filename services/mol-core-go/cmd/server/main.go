package main

import (
	_ "embed"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"ra3-molstudio/services/mol-core-go/internal/apiserver"
	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

//go:embed web/index.html
var embeddedUI []byte

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data-dir", filepath.Join(os.TempDir(), "ra3-molstudio-v9-data"), "Persistent project data directory")
	oidcIssuer := flag.String("oidc-issuer", os.Getenv("OIDC_ISSUER"), "OIDC 1.0 Issuer URL (leave empty for built-in OIDC Sandbox)")
	oidcClientID := flag.String("oidc-client-id", os.Getenv("OIDC_CLIENT_ID"), "OIDC Client ID")
	oidcClientSecret := flag.String("oidc-client-secret", os.Getenv("OIDC_CLIENT_SECRET"), "OIDC Client Secret")
	oidcRedirectURI := flag.String("oidc-redirect-uri", os.Getenv("OIDC_REDIRECT_URI"), "OIDC Redirect URI (e.g. https://host/api/v1/auth/oidc/callback)")
	sessionSecret := flag.String("session-secret", os.Getenv("SESSION_SECRET"), "Session signing key")
	flag.Parse()

	projects, err := workspace.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("init project store failed: %v", err)
	}
	authMgr := auth.NewManager(auth.OIDCConfig{
		Enabled:      true,
		Issuer:       *oidcIssuer,
		ClientID:     *oidcClientID,
		ClientSecret: *oidcClientSecret,
		RedirectURI:  *oidcRedirectURI,
		SessionKey:   *sessionSecret,
	})

	srv := apiserver.New(authMgr, projects, embeddedUI, "headless-oidc-web")
	log.Printf("RA3·MolStudio v9.0 OIDC Server listening on %s (docs: /docs, mcp: /mcp)", *addr)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
