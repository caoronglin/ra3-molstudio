package apiserver

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/dbhub"
	"ra3-molstudio/services/mol-core-go/internal/decision"
	"ra3-molstudio/services/mol-core-go/internal/geom"
	"ra3-molstudio/services/mol-core-go/internal/msa"
	"ra3-molstudio/services/mol-core-go/internal/parser"
	"ra3-molstudio/services/mol-core-go/internal/provenance"
	"ra3-molstudio/services/mol-core-go/internal/pymol"
	"ra3-molstudio/services/mol-core-go/internal/qc"
	"ra3-molstudio/services/mol-core-go/internal/tooluniverse"
	"ra3-molstudio/services/mol-core-go/internal/version"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

//go:embed data/AF-Q1W5S8.pdb
var defaultZmRA3PDB string

//go:embed data/docs.html
var embeddedDocsHTML []byte

type Server struct {
	authMgr         *auth.Manager
	projects        *workspace.Store
	embeddedUI      []byte
	mode            string
	allowedOrigins  []string
	allowFileOrigin bool
	mcpLimiter      *tokenBucket
	extScorer       decision.ExternalScorer
	extraRoutes     func(*http.ServeMux) // test-only hook for explicit 500-path coverage
}

func New(authMgr *auth.Manager, projects *workspace.Store, embeddedUI []byte, mode string) *Server {
	return &Server{
		authMgr:         authMgr,
		projects:        projects,
		embeddedUI:      embeddedUI,
		mode:            mode,
		allowedOrigins:  []string{"https://caoronglin.github.io"},
		allowFileOrigin: true,
		mcpLimiter:      newTokenBucket(20, 40),
		extScorer:       decision.ExternalScorerFromEnv(),
	}
}

// SetExternalScorer configures an optional pluggable ExternalScorer (e.g.
// HTTP or local ONNX ESM-2 adapter). Pass nil to run 100% offline.
func (s *Server) SetExternalScorer(ext decision.ExternalScorer) {
	s.extScorer = ext
}

// SetAllowedOrigins replaces the explicit CORS allowlist. Loopback HTTP
// origins are always accepted for local development.
func (s *Server) SetAllowedOrigins(origins []string) {
	s.allowedOrigins = append([]string(nil), origins...)
}

// SetFileOriginAllowed controls whether file:// pages (Origin: null) may call
// this server. It is enabled by default for the offline desktop workbench.
func (s *Server) SetFileOriginAllowed(allow bool) { s.allowFileOrigin = allow }

// SetMCPRateLimit configures the per-process token bucket. Non-positive
// values restore the defaults (20 rps, burst 40).
func (s *Server) SetMCPRateLimit(rps, burst float64) {
	s.mcpLimiter = newTokenBucket(rps, burst)
}

// SetInputSHA256 records the scientific input digest for the current
// response. Handlers may call this when the input is a bundled fixture rather
// than the request body.
func SetInputSHA256(w http.ResponseWriter, digest string) {
	if aw, ok := w.(*auditWriter); ok {
		aw.SetInputSHA256(digest)
	}
}

// SetInputBytes hashes a canonical scientific input explicitly.
func SetInputBytes(w http.ResponseWriter, raw []byte) {
	if aw, ok := w.(*auditWriter); ok {
		aw.setInputBytes(raw)
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(s.embeddedUI)
	})
	mux.HandleFunc("/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(bytes.ReplaceAll(embeddedDocsHTML, []byte("__VERSION__"), []byte(version.String)))
	})
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/manifest.json", s.handleManifest)
	mux.HandleFunc("/sw.js", s.handleSW)

	// OpenID Connect 1.0 Authentication (Zero Multi-Tenant)
	mux.HandleFunc("/api/v1/auth/config", s.handleAuthConfig)
	mux.HandleFunc("/api/v1/auth/oidc/login", s.handleOIDCLogin)
	mux.HandleFunc("/api/v1/auth/oidc/callback", s.handleOIDCCallback)
	mux.HandleFunc("/api/v1/auth/oidc/dev-login", s.handleOIDCDevLogin)
	mux.HandleFunc("/api/v1/auth/me", s.handleMe)
	mux.HandleFunc("/api/v1/auth/logout", s.handleLogout)

	// Single-Level User Projects
	mux.HandleFunc("/api/v1/projects", s.handleProjects)
	mux.HandleFunc("/api/v1/projects/switch", s.handleSwitchProject)
	mux.HandleFunc("/api/v1/projects/", s.handleProjectSubroutes)

	// Structural Biology Scientific APIs & MCP
	mux.HandleFunc("/api/v1/parse", s.handleParse)
	mux.HandleFunc("/api/v1/pymol/compile", s.handlePyMOLCompile)
	mux.HandleFunc("/api/v1/pymol/export", s.handlePyMOLExport)
	mux.HandleFunc("/api/v1/chimerax/export", s.handleChimeraXExport)
	mux.HandleFunc("/api/v1/tooluniverse/tools", s.handleToolUniverseList)
	mux.HandleFunc("/api/v1/tooluniverse/invoke", s.handleToolUniverseInvoke)
	mux.HandleFunc("/api/v1/geom/rmsd", s.handleRMSD)
	mux.HandleFunc("/api/v1/geom/interface", s.handleChainInterface)
	mux.HandleFunc("/api/v1/geom/md-stats", s.handleMDStats)
	mux.HandleFunc("/api/v1/decision/evaluate", s.handleDecisionEvaluate)
	mux.HandleFunc("/api/v1/decision/rank", s.handleDecisionRank)
	mux.HandleFunc("/api/v1/decision/evaluate-any", s.handleDecisionEvaluateAny)
	mux.HandleFunc("/api/v1/decision/scan", s.handleDecisionScan)
	mux.HandleFunc("/api/v1/qc/sequence-props", s.handleQCSeqProps)
	mux.HandleFunc("/api/v1/qc/contact-map", s.handleQCContactMap)
	mux.HandleFunc("/api/v1/db/registry", s.handleDBRegistry)
	mux.HandleFunc("/api/v1/db/query", s.handleDBQuery)
	mux.HandleFunc("/api/v1/msa/conservation", s.handleMSAConservation)
	mux.HandleFunc("/api/v1/docking/vina-status", s.handleVinaStatus)
	mux.HandleFunc("/api/v1/provenance/snapshot", s.handleSnapshot)
	mux.HandleFunc("/api/v1/provenance/verify", s.handleVerifySnapshot)
	mux.HandleFunc("/api/v1/fetch/", s.handleFetchProxy)
	mux.HandleFunc("/api/v1/decision/dms-matrix", s.handleDMSMatrix)
	mux.HandleFunc("/api/v1/decision/scorer", s.handleDecisionScorer)
	mux.HandleFunc("/api/v1/geom/superpose", s.handleSuperpose)
	mux.HandleFunc("/api/v1/qc/druggability", s.handleDruggability)
	mux.HandleFunc("/api/v1/qc/detect-pockets", s.handleDetectPockets)
	mux.HandleFunc("/api/v1/qc/bio-audit", s.handleBioAudit)
	mux.HandleFunc("/api/v1/structures/zmra3.pdb", s.handleDefaultZmRA3PDB)
	mux.HandleFunc("/mcp", s.handleMCP)
	if s.extraRoutes != nil {
		s.extraRoutes(mux)
	}
	return s.corsMiddleware(s.securityMiddleware(mux))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return
	}
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	maxAge := 7 * 24 * 3600
	if token == "" {
		maxAge = -1
	}
	cfg := s.authMgr.Config()
	secure := cfg.SecureCookie || (r.TLS != nil) || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	cfg := s.authMgr.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"service":        version.ServiceName,
		"version":        version.String,
		"mode":           s.mode,
		"authMode":       map[bool]string{true: "oidc", false: "local"}[cfg.Enabled],
		"oidcEnabled":    cfg.Enabled,
		"sandboxMode":    cfg.Enabled && cfg.SandboxEnabled && strings.TrimSpace(cfg.Issuer) == "",
		"sandboxEnabled": cfg.SandboxEnabled,
		"secureCookie":   cfg.SecureCookie,
		"docsUrl":        "/docs",
		"mcpUrl":         "/mcp",
	})
}

func (s *Server) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.authMgr.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"oidcEnabled":    cfg.Enabled,
		"issuer":         cfg.Issuer,
		"clientId":       cfg.ClientID,
		"sandboxMode":    cfg.Enabled && cfg.SandboxEnabled && strings.TrimSpace(cfg.Issuer) == "",
		"sandboxEnabled": cfg.SandboxEnabled,
		"loginUrl":       "/api/v1/auth/oidc/login",
	})
}

func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	cfg := s.authMgr.Config()
	if !cfg.Enabled {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if strings.TrimSpace(cfg.Issuer) == "" {
		if cfg.SandboxEnabled {
			http.Redirect(w, r, "/?sandbox=1", http.StatusFound)
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "external OIDC issuer not configured and sandbox login is disabled; start with -oidc-issuer or explicitly -enable-sandbox on loopback",
		})
		return
	}
	authURL, _, err := s.authMgr.BuildAuthorizeURL()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if state == "" || code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing OIDC state or code"})
		return
	}
	claims, err := s.authMgr.ExchangeCode(state, code)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	tok, err := s.authMgr.SignSession(claims)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.setSessionCookie(w, r, tok)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) handleOIDCDevLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	cfg := s.authMgr.Config()
	if !cfg.Enabled || !cfg.SandboxEnabled || strings.TrimSpace(cfg.Issuer) != "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "sandbox login is disabled; restart on loopback with -enable-sandbox and no -oidc-issuer"})
		return
	}
	var body struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	if err := decodeJSONBody(r, &body); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	claims, tok, err := s.authMgr.IssueSandboxUser(body.Email, body.Name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.setSessionCookie(w, r, tok)
	// The session token is delivered only through an HttpOnly cookie.
	writeJSON(w, http.StatusOK, map[string]any{"user": claims, "authenticated": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.setSessionCookie(w, r, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authMgr.ResolveRequest(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false, "oidcEnabled": s.authMgr.Config().Enabled})
		return
	}
	projs, active := s.projects.ListForUser(u.Sub)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":   true,
		"oidcEnabled":     s.authMgr.Config().Enabled,
		"user":            u,
		"projects":        projs,
		"activeProjectId": active,
	})
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authMgr.ResolveRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "OIDC authentication required"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		projs, active := s.projects.ListForUser(u.Sub)
		writeJSON(w, http.StatusOK, map[string]any{"projects": projs, "activeProjectId": active})
	case http.MethodPost:
		var body struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Visibility  string `json:"visibility"`
		}
		if err := decodeJSONBody(r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		p, err := s.projects.CreateProject(u.Sub, body.Name, body.Description, body.Visibility)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, p)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleSwitchProject(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authMgr.ResolveRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "OIDC authentication required"})
		return
	}
	var body struct {
		ProjectID string `json:"projectId"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	p, err := s.projects.SwitchProject(u.Sub, body.ProjectID)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleProjectSubroutes(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authMgr.ResolveRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "OIDC authentication required"})
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/projects/"), "/"), "/")
	if len(parts) < 2 || parts[1] != "items" {
		http.NotFound(w, r)
		return
	}
	projID := parts[0]
	switch r.Method {
	case http.MethodGet:
		items, err := s.projects.ListItems(u.Sub, projID)
		if err != nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var body struct {
			Kind    string `json:"kind"`
			Title   string `json:"title"`
			Summary string `json:"summary"`
			Payload string `json:"payload"`
		}
		if err := decodeJSONBody(r, &body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		it, err := s.projects.AddItem(u.Sub, projID, body.Kind, body.Title, body.Summary, body.Payload)
		if err != nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, it)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleParse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		id = "UPLOADED"
	}
	st, err := parser.ParseAuto(id, r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	hbonds := geom.DetectPocketHBonds(st.Atoms, 3.5)
	writeJSON(w, http.StatusOK, map[string]any{"structure": st, "hbonds": hbonds})
}

func (s *Server) handlePyMOLCompile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Script string `json:"script"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	actions, err := pymol.Compile(body.Script)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"actions": actions})
}

func (s *Server) handlePyMOLExport(w http.ResponseWriter, r *http.Request) {
	var req pymol.SceneExportRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"pml": pymol.ExportPML(req)})
}

func (s *Server) handleRMSD(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mobile []geom.Vec3 `json:"mobile"`
		Target []geom.Vec3 `json:"target"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	res, err := geom.KabschRMSD(body.Mobile, body.Target)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDecisionScorer(w http.ResponseWriter, r *http.Request) {
	provider := ""
	if s.extScorer != nil {
		provider = s.extScorer.Name()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"modelVersion":     decision.ModelVersion,
		"externalEnabled":  s.extScorer != nil,
		"externalProvider": provider,
	})
}

func (s *Server) handleDecisionEvaluate(w http.ResponseWriter, r *http.Request) {
	var in decision.MutationInput
	if err := decodeJSONBody(r, &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if s.extScorer != nil {
		res, _, err := decision.EvaluateWithExternal(in, s.extScorer)
		if err != nil {
			w.Header().Set("X-External-Scorer-Error", err.Error())
		} else {
			w.Header().Set("X-External-Scorer", s.extScorer.Name())
		}
		writeJSON(w, http.StatusOK, res)
		return
	}
	writeJSON(w, http.StatusOK, decision.EvaluateMutation(in))
}

func (s *Server) handleDecisionRank(w http.ResponseWriter, r *http.Request) {
	var wts decision.BreedingWeights
	if err := decodeJSONBody(r, &wts); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ranked": decision.RankBreedingTargets(wts)})
}

func (s *Server) handleDecisionEvaluateAny(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mutation      string   `json:"mutation"`
		BurialCN10    *int     `json:"burialCn10"`
		PocketDistAng *float64 `json:"pocketDistAng"`
		Conservation  *float64 `json:"conservation"`
		InIDR         bool     `json:"inIdr"`
		InNLS         bool     `json:"inNls"`
		PLDDT         *float64 `json:"plddt"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.BurialCN10 == nil || body.PocketDistAng == nil || body.Conservation == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "burialCn10, pocketDistAng and conservation are required; no centroid/0.72/85 fallback is permitted"})
		return
	}
	if s.extScorer != nil {
		if _, _, _, parseErr := decision.ParseMutationCode(body.Mutation); parseErr != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": parseErr.Error()})
			return
		}
		res, extErr := decision.EvaluateAnyMutationWithExternal(body.Mutation, *body.BurialCN10, *body.PocketDistAng, *body.Conservation, body.InIDR, body.InNLS, body.PLDDT, s.extScorer)
		if extErr != nil {
			w.Header().Set("X-External-Scorer-Error", extErr.Error())
		} else {
			w.Header().Set("X-External-Scorer", s.extScorer.Name())
		}
		writeJSON(w, http.StatusOK, res)
		return
	}
	res, err := decision.EvaluateAnyMutationWithPLDDT(body.Mutation, *body.BurialCN10, *body.PocketDistAng, *body.Conservation, body.InIDR, body.InNLS, body.PLDDT)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDecisionScan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"length": 361, "profile": decision.ScanZmRA3Profile()})
}

func (s *Server) handleQCSeqProps(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Sequence string `json:"sequence"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, qc.ComputeSequenceProps(body.Sequence))
}

func (s *Server) handleQCContactMap(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Atoms []qc.CA `json:"atoms"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, qc.ComputeContactSummary(body.Atoms))
}

func (s *Server) handleDBRegistry(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"count": len(dbhub.Registry()), "databases": dbhub.Registry()})
}

func (s *Server) handleDBQuery(w http.ResponseWriter, r *http.Request) {
	dbKey := r.URL.Query().Get("db")
	q := r.URL.Query().Get("q")
	status, ct, data, err := dbhub.QueryUpstream(dbKey, q)
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func (s *Server) handleMSAConservation(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	raw := strings.TrimSpace(string(body))
	if strings.HasPrefix(raw, "{") {
		var jb struct {
			Alignment string `json:"alignment"`
		}
		if err := json.Unmarshal(body, &jb); err == nil && jb.Alignment != "" {
			raw = jb.Alignment
		}
	}
	writeJSON(w, http.StatusOK, msa.ComputeConservation(raw))
}

func (s *Server) handleChainInterface(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Atoms     []geom.ChainAtom `json:"atoms"`
		Cutoff    float64          `json:"cutoff"`
		CutoffAng float64          `json:"cutoffAng"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	cut := body.Cutoff
	if body.CutoffAng > 0 {
		cut = body.CutoffAng
	}
	contacts := geom.DetectChainInterface(body.Atoms, cut)
	writeJSON(w, http.StatusOK, map[string]any{"count": len(contacts), "contacts": contacts})
}

func (s *Server) handleMDStats(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Frames [][]geom.Vec3 `json:"frames"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rmsd, rmsf := geom.ComputeTrajectoryStats(body.Frames)
	writeJSON(w, http.StatusOK, map[string]any{"rmsd": rmsd, "rmsf": rmsf})
}

func (s *Server) handleVinaStatus(w http.ResponseWriter, r *http.Request) {
	p, err := exec.LookPath("vina")
	writeJSON(w, http.StatusOK, map[string]any{"available": err == nil, "binaryPath": p})
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	manifest := map[string]string{
		"name":             "RA3·MolStudio v" + version.String,
		"short_name":       "MolStudio",
		"version":          version.String,
		"start_url":        "/",
		"display":          "standalone",
		"background_color": "#f5f5f5",
		"theme_color":      "#1677ff",
	}
	if err := json.NewEncoder(w).Encode(manifest); err != nil {
		return
	}
}

func (s *Server) handleSW(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	_, _ = w.Write([]byte(`self.addEventListener('install',e=>self.skipWaiting());self.addEventListener('activate',e=>e.waitUntil(self.clients.claim()));self.addEventListener('fetch',e=>e.respondWith(fetch(e.request).catch(()=>caches.match(e.request))));`))
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var body provenance.SnapshotInputs
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rec, err := provenance.CreateSnapshot(body.StructureID, body.PMLScript, body.Metrics)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleVerifySnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var body struct {
		provenance.SnapshotInputs
		SHA256         string                      `json:"sha256"`
		ExpectedSHA256 string                      `json:"expectedSha256"`
		Receipt        *provenance.SnapshotReceipt `json:"receipt"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.Receipt != nil {
		ok, recomputed, err := provenance.VerifyReceipt(*body.Receipt)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"valid": ok, "matches": ok, "recomputedSha256": recomputed, "algorithm": "SHA-256"})
		return
	}
	expected := body.ExpectedSHA256
	if expected == "" {
		expected = body.SHA256
	}
	if expected == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sha256/expectedSha256 or receipt is required"})
		return
	}
	ok, recomputed, err := provenance.VerifySnapshot(body.SnapshotInputs, expected)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": ok, "matches": ok, "recomputedSha256": recomputed, "algorithm": "SHA-256"})
}

func (s *Server) handleFetchProxy(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/fetch/"), "/")
	if len(parts) < 2 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "use /api/v1/fetch/{afdb|pdb}/{id}"})
		return
	}
	src, id := strings.ToLower(parts[0]), strings.ToUpper(parts[1])
	var targetURL string
	switch src {
	case "afdb":
		targetURL = fmt.Sprintf("https://alphafold.ebi.ac.uk/files/AF-%s-F1-model_v4.pdb", id)
	case "pdb":
		targetURL = fmt.Sprintf("https://files.rcsb.org/download/%s.pdb", id)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported source"})
		return
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(targetURL)
	if err != nil || resp.StatusCode != http.StatusOK {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream fetch failed"})
		return
	}
	defer resp.Body.Close()
	st, err := parser.ParseAuto(id, io.LimitReader(resp.Body, 25<<20))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDMSMatrix(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StartPos int `json:"startPos"`
		EndPos   int `json:"endPos"`
	}
	if r.Method == http.MethodPost {
		if err := decodeJSONBody(r, &body); err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	if body.StartPos == 0 {
		body.StartPos = 335
		body.EndPos = 356
	}
	writeJSON(w, http.StatusOK, decision.ComputeDMSMatrix(body.StartPos, body.EndPos))
}

func (s *Server) handleSuperpose(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mobile         []geom.Vec3 `json:"mobile"`
		Target         []geom.Vec3 `json:"target"`
		MobileSeq      string      `json:"mobileSeq"`
		TargetSeq      string      `json:"targetSeq"`
		MobileSequence string      `json:"mobileSequence"`
		TargetSequence string      `json:"targetSequence"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	mseq := body.MobileSeq
	if mseq == "" {
		mseq = body.MobileSequence
	}
	tseq := body.TargetSeq
	if tseq == "" {
		tseq = body.TargetSequence
	}
	m, err := geom.ComputeSuperposeMetricsWithSequences(body.Mobile, body.Target, mseq, tseq)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDruggability(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Atoms        []qc.CA     `json:"atoms"`
		ResNames     []string    `json:"resNames"`
		PocketCenter *[3]float64 `json:"pocketCenter"`
		PocketRadius float64     `json:"pocketRadius"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(body.Atoms) == 0 || len(body.ResNames) != len(body.Atoms) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "atoms and residue names of equal length are required; no centroid fallback is permitted"})
		return
	}
	if body.PocketCenter == nil || body.PocketRadius <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "an experimentally defined pocketCenter and positive pocketRadius are required"})
		return
	}
	writeJSON(w, http.StatusOK, qc.AnalyzeDruggability(body.Atoms, body.ResNames, *body.PocketCenter, body.PocketRadius))
}

func (s *Server) handleDetectPockets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var body struct {
		PDB  string `json:"pdb"`
		TopK int    `json:"topK"`
	}
	err := decodeJSONBody(r, &body)
	if err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	pdbText := strings.TrimSpace(body.PDB)
	if pdbText == "" {
		pdbText = defaultZmRA3PDB
		SetInputBytes(w, []byte(defaultZmRA3PDB))
	}
	pockets := qc.DetectPocketsFromPDB(pdbText, body.TopK)
	if len(pockets) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no valid protein cavities detected (at least 12 Cα residues required)"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pocketCount": len(pockets),
		"pockets":     pockets,
	})
}

func (s *Server) handleDefaultZmRA3PDB(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "chemical/x-pdb; charset=utf-8")
	_, _ = w.Write([]byte(defaultZmRA3PDB))
}

func (s *Server) handleBioAudit(w http.ResponseWriter, r *http.Request) {
	pdbText := defaultZmRA3PDB
	custom := false
	if r.Method == http.MethodPost && r.Body != nil {
		var body struct {
			PDB string `json:"pdb"`
		}
		err := decodeJSONBody(r, &body)
		if err != nil && !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(body.PDB) != "" {
			pdbText = body.PDB
			custom = true
		}
	}
	if !custom {
		SetInputBytes(w, []byte(defaultZmRA3PDB))
	}
	writeJSON(w, http.StatusOK, qc.RunBioAudit(pdbText))
}

func numericArg(args map[string]any, key string) (float64, bool) {
	if args == nil {
		return 0, false
	}
	switch v := args[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// handleMCP implements a Streamable HTTP JSON-RPC 2.0 Model Context Protocol endpoint for AI agents.
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{
			"protocol": "MCP-JSONRPC-2.0",
			"server":   version.ServiceName,
			"tools":    []string{"evaluate_mutation", "dms_matrix", "bio_audit", "detect_pockets", "msa_conservation", "db_registry"},
		})
		return
	}
	var req struct {
		JSONRPC string         `json:"jsonrpc"`
		ID      any            `json:"id"`
		Method  string         `json:"method"`
		Params  map[string]any `json:"params"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": err.Error()}})
		return
	}
	switch req.Method {
	case "initialize":
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0", "id": req.ID,
			"result": map[string]any{
				"protocolVersion": "2025-03-26",
				"serverInfo":      map[string]string{"name": version.ServiceName, "version": version.String},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			},
		})
	case "tools/list":
		mcpTools := []map[string]any{
			{"name": "evaluate_mutation", "description": "Evaluate any ZmRA3 point mutation with real AF-Q1W5S8 3D burial, T6P pocket distance, ClustalO conservation, and BLOSUM62"},
			{"name": "dms_matrix", "description": "Run 20-AA in-silico Deep Mutational Scanning on the real Q1W5S8 sequence and return Pareto-optimal breeding targets"},
			{"name": "bio_audit", "description": "Run real Ramachandran (phi/psi), peptide bond, and HAD Motif I-IV 3D stereochemical authenticity audit on ZmRA3 or custom PDB"},
			{"name": "detect_pockets", "description": "Automatically detect putative ligand-binding cavities on any PDB protein using 3D Cα burial concavity and physicochemical lining"},
			{"name": "msa_conservation", "description": "Compute Shannon entropy evolutionary conservation from a FASTA/CLUSTAL alignment"},
			{"name": "db_registry", "description": "List all 8 federated structural biology databases"},
			{"name": "export_chimerax_cxc", "description": "Export reproducible UCSF ChimeraX .cxc visualization script with lighting and silhouettes"},
			{"name": "tooluniverse_list", "description": "List all 12 Harvard Zitnik Lab ToolUniverse structural_biology_tools.json tools"},
		}
		for _, tu := range tooluniverse.ListTools("") {
			mcpTools = append(mcpTools, map[string]any{"name": tu.Name, "description": "[ToolUniverse] " + tu.Description})
		}
		writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"tools": mcpTools}})
	case "tools/call":
		name, _ := req.Params["name"].(string)
		args, _ := req.Params["arguments"].(map[string]any)
		var out any
		switch name {
		case "dms_matrix":
			st, en := 335, 356
			if v, ok := args["startPos"].(float64); ok {
				st = int(v)
			}
			if v, ok := args["endPos"].(float64); ok {
				en = int(v)
			}
			out = decision.ComputeDMSMatrix(st, en)
		case "bio_audit":
			pdbText, _ := args["pdb"].(string)
			if strings.TrimSpace(pdbText) == "" {
				pdbText = defaultZmRA3PDB
			}
			out = qc.RunBioAudit(pdbText)
		case "detect_pockets":
			pdbText, _ := args["pdb"].(string)
			if strings.TrimSpace(pdbText) == "" {
				pdbText = defaultZmRA3PDB
			}
			topK := 3
			if v, ok := args["topK"].(float64); ok && int(v) > 0 {
				topK = int(v)
			}
			out = qc.DetectPocketsFromPDB(pdbText, topK)
		case "msa_conservation":
			aln, _ := args["alignment"].(string)
			out = msa.ComputeConservation(aln)
		case "db_registry":
			out = dbhub.Registry()
		case "evaluate_mutation":
			mut, _ := args["mutation"].(string)
			wt, pos, _, parseErr := decision.ParseMutationCode(mut)
			if parseErr != nil {
				writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32602, "message": parseErr.Error()}})
				return
			}
			cn10, pdist, cons := 0, 0.0, 0.0
			inIDR, inNLS := false, false
			var plddt *float64
			hasCN, hasPD, hasCons := false, false, false
			if pos >= 1 && pos <= 361 {
				site := decision.ZmRA3RealProfile[pos]
				if site.AA != wt {
					writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32602, "message": fmt.Sprintf("wild-type mismatch: Q1W5S8 position %d is %c", pos, site.AA)}})
					return
				}
				cn10, pdist, cons = site.CN10, site.PocketDistAng, site.Conservation
				inIDR, inNLS = pos <= 95, pos >= 350 && pos <= 356
				plddt = &site.PLDDT
				hasCN, hasPD, hasCons = true, true, true
			}
			if v, ok := numericArg(args, "burialCn10"); ok {
				cn10, hasCN = int(v), true
			}
			if v, ok := numericArg(args, "pocketDistAng"); ok {
				pdist, hasPD = v, true
			}
			if v, ok := numericArg(args, "conservation"); ok {
				cons, hasCons = v, true
			}
			if v, ok := args["inIdr"].(bool); ok {
				inIDR = v
			}
			if v, ok := args["inNls"].(bool); ok {
				inNLS = v
			}
			if v, ok := numericArg(args, "plddt"); ok {
				plddt = &v
			}
			if !hasCN || !hasPD || !hasCons {
				writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32602, "message": "non-Q1W5S8 position requires explicit burialCn10, pocketDistAng and conservation; no synthetic defaults are used"}})
				return
			}
			res, err := decision.EvaluateAnyMutationWithPLDDT(mut, cn10, pdist, cons, inIDR, inNLS, plddt)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32602, "message": err.Error()}})
				return
			}
			out = res
		case "export_chimerax_cxc":
			structID, _ := args["structureId"].(string)
			if structID == "" {
				structID = "AF-Q1W5S8-F1"
			}
			lighting, _ := args["lighting"].(string)
			if lighting == "" {
				lighting = "soft"
			}
			silh, _ := args["silhouettes"].(bool)
			out = map[string]string{"format": "chimerax-cxc", "script": pymol.ExportCXC(pymol.SceneExportRequest{StructureID: structID, BgColor: "white", Lighting: lighting, Silhouettes: silh, ShowCartoon: true, ShowHBonds: true})}
		case "tooluniverse_list":
			q, _ := args["q"].(string)
			out = tooluniverse.ListTools(q)
		default:
			if _, ok := tooluniverse.FindTool(name); ok {
				pdbText, _ := args["pdb"].(string)
				if strings.TrimSpace(pdbText) == "" {
					pdbText = defaultZmRA3PDB
				}
				res, err := tooluniverse.Invoke(name, args, pdbText)
				if err != nil {
					writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32602, "message": err.Error()}})
					return
				}
				out = res
			} else {
				writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32601, "message": "unknown tool: " + name}})
				return
			}
		}
		raw, err := json.Marshal(out)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32603, "message": err.Error()}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0", "id": req.ID,
			"result": map[string]any{"content": []map[string]any{{"type": "text", "text": string(raw)}}},
		})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32601, "message": "method not found"}})
	}
}

func (s *Server) handleChimeraXExport(w http.ResponseWriter, r *http.Request) {
	var req pymol.SceneExportRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"format": "chimerax-cxc",
		"script": pymol.ExportCXC(req),
	})
}

func (s *Server) handleToolUniverseList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	tools := tooluniverse.ListTools(q)
	writeJSON(w, http.StatusOK, map[string]any{
		"source":     "Harvard Zitnik Lab ToolUniverse",
		"configFile": tooluniverse.ConfigFilePath,
		"docsUrl":    tooluniverse.OfficialDocsURL,
		"count":      len(tools),
		"tools":      tools,
	})
}

func (s *Server) handleToolUniverseInvoke(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
		PDB       string         `json:"pdb"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 25<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	pdbText := body.PDB
	if strings.TrimSpace(pdbText) == "" {
		pdbText = defaultZmRA3PDB
	}
	res, err := tooluniverse.Invoke(body.Name, body.Arguments, pdbText)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}
