package apiserver

import (
	_ "embed"
	"encoding/json"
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
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

//go:embed data/AF-Q1W5S8.pdb
var defaultZmRA3PDB string

//go:embed data/docs.html
var embeddedDocsHTML []byte

type Server struct {
	authMgr    *auth.Manager
	projects   *workspace.Store
	embeddedUI []byte
	mode       string
}

func New(authMgr *auth.Manager, projects *workspace.Store, embeddedUI []byte, mode string) *Server {
	return &Server{
		authMgr:    authMgr,
		projects:   projects,
		embeddedUI: embeddedUI,
		mode:       mode,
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
		_, _ = w.Write(embeddedDocsHTML)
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
	mux.HandleFunc("/api/v1/fetch/", s.handleFetchProxy)
	mux.HandleFunc("/api/v1/decision/dms-matrix", s.handleDMSMatrix)
	mux.HandleFunc("/api/v1/geom/superpose", s.handleSuperpose)
	mux.HandleFunc("/api/v1/qc/druggability", s.handleDruggability)
	mux.HandleFunc("/api/v1/qc/bio-audit", s.handleBioAudit)
	mux.HandleFunc("/api/v1/structures/zmra3.pdb", s.handleDefaultZmRA3PDB)
	mux.HandleFunc("/mcp", s.handleMCP)
	return withCORS(mux)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func setSessionCookie(w http.ResponseWriter, token string) {
	maxAge := 7 * 24 * 3600
	if token == "" {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	cfg := s.authMgr.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"service":     "ra3-molstudio-v12",
		"version":     "12.0.0",
		"mode":        s.mode,
		"authMode":    map[bool]string{true: "oidc", false: "local"}[cfg.Enabled],
		"oidcEnabled": cfg.Enabled,
		"sandboxMode": cfg.Enabled && strings.TrimSpace(cfg.Issuer) == "",
		"docsUrl":     "/docs",
		"mcpUrl":      "/mcp",
	})
}

func (s *Server) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.authMgr.Config()
	writeJSON(w, http.StatusOK, map[string]any{
		"oidcEnabled": cfg.Enabled,
		"issuer":      cfg.Issuer,
		"clientId":    cfg.ClientID,
		"sandboxMode": cfg.Enabled && strings.TrimSpace(cfg.Issuer) == "",
		"loginUrl":    "/api/v1/auth/oidc/login",
	})
}

func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	cfg := s.authMgr.Config()
	if !cfg.Enabled {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if strings.TrimSpace(cfg.Issuer) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "external OIDC issuer not configured; use /api/v1/auth/oidc/dev-login or start server with -oidc-issuer",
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
	setSessionCookie(w, tok)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) handleOIDCDevLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
		return
	}
	var body struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	claims, tok, err := s.authMgr.IssueSandboxUser(body.Email, body.Name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	setSessionCookie(w, tok)
	writeJSON(w, http.StatusOK, map[string]any{"user": claims, "token": tok})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	setSessionCookie(w, "")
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
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
	st, err := parser.ParseAuto(id, io.LimitReader(r.Body, 25<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	hbonds := geom.DetectPocketHBonds(st.Atoms, 3.5)
	writeJSON(w, http.StatusOK, map[string]any{"structure": st, "hbonds": hbonds})
}

func (s *Server) handlePyMOLCompile(w http.ResponseWriter, r *http.Request) {
	var body struct{ Script string `json:"script"` }
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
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
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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

func (s *Server) handleDecisionEvaluate(w http.ResponseWriter, r *http.Request) {
	var in decision.MutationInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, decision.EvaluateMutation(in))
}

func (s *Server) handleDecisionRank(w http.ResponseWriter, r *http.Request) {
	var wts decision.BreedingWeights
	_ = json.NewDecoder(r.Body).Decode(&wts)
	writeJSON(w, http.StatusOK, map[string]any{"ranked": decision.RankBreedingTargets(wts)})
}

func (s *Server) handleDecisionEvaluateAny(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mutation      string  `json:"mutation"`
		BurialCN10    int     `json:"burialCn10"`
		PocketDistAng float64 `json:"pocketDistAng"`
		Conservation  float64 `json:"conservation"`
		InIDR         bool    `json:"inIdr"`
		InNLS         bool    `json:"inNls"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	res, err := decision.EvaluateAnyMutation(body.Mutation, body.BurialCN10, body.PocketDistAng, body.Conservation, body.InIDR, body.InNLS)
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
	var body struct{ Sequence string `json:"sequence"` }
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, qc.ComputeSequenceProps(body.Sequence))
}

func (s *Server) handleQCContactMap(w http.ResponseWriter, r *http.Request) {
	var body struct{ Atoms []qc.CA `json:"atoms"` }
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	raw := strings.TrimSpace(string(body))
	if strings.HasPrefix(raw, "{") {
		var jb struct{ Alignment string `json:"alignment"` }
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
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
	var body struct{ Frames [][]geom.Vec3 `json:"frames"` }
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
	_, _ = w.Write([]byte(`{"name":"RA3·MolStudio v6.1","short_name":"MolStudio","start_url":"/","display":"standalone","background_color":"#f5f5f5","theme_color":"#1677ff"}`))
}

func (s *Server) handleSW(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	_, _ = w.Write([]byte(`self.addEventListener('install',e=>self.skipWaiting());self.addEventListener('activate',e=>e.waitUntil(self.clients.claim()));self.addEventListener('fetch',e=>e.respondWith(fetch(e.request).catch(()=>caches.match(e.request))));`))
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StructureID string            `json:"structureId"`
		PMLScript   string            `json:"pmlScript"`
		Metrics     map[string]string `json:"metrics"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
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
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if body.StartPos == 0 {
		body.StartPos = 335
		body.EndPos = 356
	}
	writeJSON(w, http.StatusOK, decision.ComputeDMSMatrix(body.StartPos, body.EndPos))
}

func (s *Server) handleSuperpose(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mobile []geom.Vec3 `json:"mobile"`
		Target []geom.Vec3 `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	m, err := geom.ComputeSuperposeMetrics(body.Mobile, body.Target)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDruggability(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Atoms        []qc.CA    `json:"atoms"`
		ResNames     []string   `json:"resNames"`
		PocketCenter [3]float64 `json:"pocketCenter"`
		PocketRadius float64    `json:"pocketRadius"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, qc.AnalyzeDruggability(body.Atoms, body.ResNames, body.PocketCenter, body.PocketRadius))
}

func (s *Server) handleDefaultZmRA3PDB(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "chemical/x-pdb; charset=utf-8")
	_, _ = w.Write([]byte(defaultZmRA3PDB))
}

func (s *Server) handleBioAudit(w http.ResponseWriter, r *http.Request) {
	pdbText := defaultZmRA3PDB
	if r.Method == http.MethodPost && r.Body != nil {
		var body struct {
			PDB string `json:"pdb"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 25<<20)).Decode(&body); err == nil && strings.TrimSpace(body.PDB) != "" {
			pdbText = body.PDB
		}
	}
	writeJSON(w, http.StatusOK, qc.RunBioAudit(pdbText))
}

// handleMCP implements a Streamable HTTP JSON-RPC 2.0 Model Context Protocol endpoint for AI agents.
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{
			"protocol": "MCP-JSONRPC-2.0",
			"server":   "ra3-molstudio-v12",
			"tools":    []string{"evaluate_mutation", "dms_matrix", "bio_audit", "msa_conservation", "db_registry"},
		})
		return
	}
	var req struct {
		JSONRPC string         `json:"jsonrpc"`
		ID      any            `json:"id"`
		Method  string         `json:"method"`
		Params  map[string]any `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": err.Error()}})
		return
	}
	switch req.Method {
	case "initialize":
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0", "id": req.ID,
			"result": map[string]any{
				"protocolVersion": "2025-03-26",
				"serverInfo":      map[string]string{"name": "ra3-molstudio-v12", "version": "12.0.0"},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			},
		})
	case "tools/list":
		mcpTools := []map[string]any{
					{"name": "evaluate_mutation", "description": "Evaluate any ZmRA3 point mutation with real AF-Q1W5S8 3D burial, T6P pocket distance, ClustalO conservation, and BLOSUM62"},
					{"name": "dms_matrix", "description": "Run 20-AA in-silico Deep Mutational Scanning on the real Q1W5S8 sequence and return Pareto-optimal breeding targets"},
					{"name": "bio_audit", "description": "Run real Ramachandran (phi/psi), peptide bond, and HAD Motif I-IV 3D stereochemical authenticity audit on ZmRA3 or custom PDB"},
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
			if v, ok := args["startPos"].(float64); ok { st = int(v) }
			if v, ok := args["endPos"].(float64); ok { en = int(v) }
			out = decision.ComputeDMSMatrix(st, en)
		case "bio_audit":
			pdbText, _ := args["pdb"].(string)
			if strings.TrimSpace(pdbText) == "" {
				pdbText = defaultZmRA3PDB
			}
			out = qc.RunBioAudit(pdbText)
		case "msa_conservation":
			aln, _ := args["alignment"].(string)
			out = msa.ComputeConservation(aln)
		case "db_registry":
			out = dbhub.Registry()
		case "evaluate_mutation":
			mut, _ := args["mutation"].(string)
			if mut == "" { mut = "D110E" }
			_, pos, _, parseErr := decision.ParseMutationCode(mut)
			cn10, pdist, cons, inIDR, inNLS := 23, 5.5, 0.96, false, false
			if parseErr == nil && pos >= 1 && pos <= 361 {
				site := decision.ZmRA3RealProfile[pos]
				cn10, pdist, cons = site.CN10, site.PocketDistAng, site.Conservation
				inIDR = pos <= 95
				inNLS = pos >= 350 && pos <= 356
			}
			res, err := decision.EvaluateAnyMutation(mut, cn10, pdist, cons, inIDR, inNLS)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32602, "message": err.Error()}})
				return
			}
			out = res
		case "export_chimerax_cxc":
			structID, _ := args["structureId"].(string)
			if structID == "" { structID = "AF-Q1W5S8-F1" }
			lighting, _ := args["lighting"].(string)
			if lighting == "" { lighting = "soft" }
			silh, _ := args["silhouettes"].(bool)
			out = map[string]string{"format": "chimerax-cxc", "script": pymol.ExportCXC(pymol.SceneExportRequest{StructureID: structID, BgColor: "white", Lighting: lighting, Silhouettes: silh, ShowCartoon: true, ShowHBonds: true})}
		case "tooluniverse_list":
			q, _ := args["q"].(string)
			out = tooluniverse.ListTools(q)
		default:
			if _, ok := tooluniverse.FindTool(name); ok {
				pdbText, _ := args["pdb"].(string)
				if strings.TrimSpace(pdbText) == "" { pdbText = defaultZmRA3PDB }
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
		raw, _ := json.Marshal(out)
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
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
