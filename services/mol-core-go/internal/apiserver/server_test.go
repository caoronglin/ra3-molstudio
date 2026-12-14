package apiserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/provenance"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

func testHandler(t *testing.T, enabled, sandbox bool) (http.Handler, *auth.Manager, *Server) {
	t.Helper()
	projects, err := workspace.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mgr := auth.NewManager(auth.OIDCConfig{Enabled: enabled, SessionKey: "apiserver-test-secret", SandboxEnabled: sandbox})
	srv := New(mgr, projects, []byte("<!doctype html><title>test</title>"), "test")
	srv.extraRoutes = func(mux *http.ServeMux) {
		mux.HandleFunc("/test/error500", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "intentional test failure", http.StatusInternalServerError)
		})
	}
	return srv.Handler(), mgr, srv
}

func request(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func requireStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("want HTTP %d, got %d: %s", want, w.Code, w.Body.String())
	}
}

func decodeMap(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response %q: %v", w.Body.String(), err)
	}
	return out
}

const miniPDB = `ATOM      1  N   ALA A   1       0.000   0.000   0.000  1.00 90.00           N
ATOM      2  CA  ALA A   1       1.000   0.000   0.000  1.00 90.00           C
ATOM      3  C   ALA A   1       2.000   0.000   0.000  1.00 90.00           C
ATOM      4  N   GLY A   2       2.300   1.200   0.000  1.00 80.00           N
ATOM      5  CA  GLY A   2       3.300   1.200   0.000  1.00 80.00           C
ATOM      6  C   GLY A   2       4.300   1.200   0.000  1.00 80.00           C
ATOM      7  N   SER A   3       4.600   2.400   0.000  1.00 70.00           N
ATOM      8  CA  SER A   3       5.600   2.400   0.000  1.00 70.00           C
ATOM      9  C   SER A   3       6.600   2.400   0.000  1.00 70.00           C
ATOM     10  N   THR A   4       6.900   3.600   0.000  1.00 60.00           N
ATOM     11  CA  THR A   4       7.900   3.600   0.000  1.00 60.00           C
ATOM     12  C   THR A   4       8.900   3.600   0.000  1.00 60.00           C
END
`

func TestPublicRoutesAndProvenanceHeaders(t *testing.T) {
	h, _, _ := testHandler(t, false, false)
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, "/", 200},
		{http.MethodGet, "/index.html", 200},
		{http.MethodGet, "/docs", 200},
		{http.MethodGet, "/manifest.json", 200},
		{http.MethodGet, "/sw.js", 200},
		{http.MethodGet, "/api/v1/health", 200},
		{http.MethodGet, "/api/v1/auth/config", 200},
		{http.MethodGet, "/api/v1/auth/me", 200},
		{http.MethodGet, "/api/v1/structures/zmra3.pdb", 200},
		{http.MethodGet, "/api/v1/db/registry", 200},
		{http.MethodGet, "/api/v1/docking/vina-status", 200},
		{http.MethodGet, "/api/v1/tooluniverse/tools", 200},
		{http.MethodGet, "/does-not-exist", 404},
		{http.MethodGet, "/test/error500", 500},
	} {
		w := request(t, h, tc.method, tc.path, "")
		requireStatus(t, w, tc.want)
	}
	health := decodeMap(t, request(t, h, http.MethodGet, "/api/v1/health", ""))
	if health["version"] != "13.0.0" || health["service"] != "ra3-molstudio" {
		t.Fatalf("unexpected health identity: %+v", health)
	}
	manifest := decodeMap(t, request(t, h, http.MethodGet, "/manifest.json", ""))
	if manifest["version"] != "13.0.0" {
		t.Fatalf("manifest version mismatch: %+v", manifest)
	}
	w := request(t, h, http.MethodPost, "/api/v1/decision/evaluate", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0,"plddt":93.6}`)
	requireStatus(t, w, 200)
	if w.Header().Get("X-Computation-Function") != "decision.EvaluateMutation" || len(w.Header().Get("X-Input-SHA256")) < 66 {
		t.Fatalf("missing computation provenance headers: %+v", w.Header())
	}
	if w.Header().Get("X-Backend-Version") != "13.0.0" {
		t.Fatalf("wrong backend version header")
	}
}

func TestComputationalRoutes(t *testing.T) {
	h, _, _ := testHandler(t, false, false)
	cases := []struct {
		path string
		body string
	}{
		{"/api/v1/parse", miniPDB},
		{"/api/v1/pymol/compile", `{"script":"show cartoon"}`},
		{"/api/v1/pymol/export", `{"structureId":"X","showCartoon":true}`},
		{"/api/v1/chimerax/export", `{"structureId":"X","lighting":"soft"}`},
		{"/api/v1/tooluniverse/invoke", `{"name":"get_biopandas_info","arguments":{},"pdb":` + jsonQuote(miniPDB) + `}`},
		{"/api/v1/geom/rmsd", `{"mobile":[[0,0,0],[1,0,0],[2,0,0],[3,0,0]],"target":[[0,0,0],[1,0,0],[2,0,0],[3,0,0]]}`},
		{"/api/v1/geom/superpose", `{"mobile":[[0,0,0],[1,0,0],[2,0,0],[3,0,0]],"target":[[0,0,0],[1,0,0],[2,0,0],[3,0,0]],"mobileSeq":"AAAA","targetSeq":"AAAA"}`},
		{"/api/v1/geom/interface", `{"atoms":[{"chain":"A","resSeq":1,"resName":"LYS","X":0,"Y":0,"Z":0},{"chain":"B","resSeq":2,"resName":"ASP","X":2,"Y":0,"Z":0}]}`},
		{"/api/v1/geom/md-stats", `{"frames":[[[0,0,0],[1,0,0],[2,0,0]],[[0,0,0],[1.1,0,0],[2.1,0,0]]]}`},
		{"/api/v1/decision/evaluate", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0}`},
		{"/api/v1/decision/evaluate-any", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0,"plddt":93.6}`},
		{"/api/v1/decision/rank", `{"yield":40,"drought":35,"safety":25}`},
		{"/api/v1/decision/scan", `{}`},
		{"/api/v1/decision/dms-matrix", `{"startPos":335,"endPos":340}`},
		{"/api/v1/qc/sequence-props", `{"sequence":"MKTAYIAKQRQISFVKSHFSRQ"}`},
		{"/api/v1/qc/contact-map", `{"atoms":[{"resSeq":1,"X":0,"Y":0,"Z":0},{"resSeq":2,"X":4,"Y":0,"Z":0}]}`},
		{"/api/v1/qc/druggability", `{"atoms":[{"resSeq":1,"X":0,"Y":0,"Z":0},{"resSeq":2,"X":4,"Y":0,"Z":0}],"resNames":["ALA","GLY"],"pocketCenter":[0,0,0],"pocketRadius":11.5}`},
		{"/api/v1/qc/bio-audit", `{"pdb":` + jsonQuote(miniPDB) + `}`},
		{"/api/v1/msa/conservation", `{"alignment":">a\nACD\n>b\nACD\n"}`},
		{"/api/v1/provenance/verify", `{"structureId":"x","pmlScript":"","metrics":{},"sha256":"0x00"}`},
	}
	for _, tc := range cases {
		w := request(t, h, http.MethodPost, tc.path, tc.body)
		if tc.path == "/api/v1/provenance/verify" {
			requireStatus(t, w, 200) // valid request, expected mismatch is false
			continue
		}
		if w.Code != 200 {
			t.Fatalf("%s failed: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	// Empty optional bodies are accepted by DMS/bio-audit/rank.
	for _, path := range []string{"/api/v1/decision/dms-matrix", "/api/v1/qc/bio-audit", "/api/v1/decision/rank"} {
		requireStatus(t, request(t, h, http.MethodPost, path, ""), 200)
	}
	// Error branches.
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/decision/evaluate", `{bad`), 400)
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/geom/superpose", `{"mobile":[[0,0,0]],"target":[[0,0,0]]}`), 400)
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/decision/evaluate-any", `{"mutation":"D362E"}`), 400)
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/qc/druggability", `{"atoms":[],"resNames":[]}`), 400)
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/qc/druggability", `{"atoms":[{"X":0,"Y":0,"Z":0}],"resNames":["ALA"]}`), 400)
	requireStatus(t, request(t, h, http.MethodGet, "/api/v1/parse", ""), 405)
	requireStatus(t, request(t, h, http.MethodGet, "/api/v1/db/query?db=unknown&q=x", ""), 400)
	requireStatus(t, request(t, h, http.MethodGet, "/api/v1/fetch/unknown/1ABC", ""), 400)
}

func jsonQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestBodyLimitAndCORS(t *testing.T) {
	h, _, _ := testHandler(t, false, false)
	large := `{"mutation":"` + strings.Repeat("A", 2<<20) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/decision/evaluate", strings.NewReader(large))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	requireStatus(t, w, 413)

	// Chunked request with unknown Content-Length is caught while reading.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/decision/evaluate", io.NopCloser(strings.NewReader(large)))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	requireStatus(t, w, 413)

	// Explicit allowlist and file:// null origin.
	req = httptest.NewRequest(http.MethodOptions, "/api/v1/decision/evaluate", nil)
	req.Header.Set("Origin", "null")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	requireStatus(t, w, 204)
	if w.Header().Get("Access-Control-Allow-Origin") != "null" || w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("file origin CORS headers missing: %+v", w.Header())
	}
	req = httptest.NewRequest(http.MethodOptions, "/api/v1/decision/evaluate", nil)
	req.Header.Set("Origin", "https://evil.example")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	requireStatus(t, w, 403)
	if w.Header().Get("Access-Control-Allow-Origin") == "*" {
		t.Fatal("wildcard CORS must not be returned")
	}
}

func TestSnapshotDeterminismAndTamperVerification(t *testing.T) {
	h, _, _ := testHandler(t, false, false)
	body := `{"structureId":"AF-Q1W5S8","pmlScript":"show cartoon","metrics":{"rmsd":"0.00"}}`
	w1 := request(t, h, http.MethodPost, "/api/v1/provenance/snapshot", body)
	requireStatus(t, w1, 200)
	var r1 provenance.SnapshotReceipt
	if err := json.Unmarshal(w1.Body.Bytes(), &r1); err != nil {
		t.Fatal(err)
	}
	w2 := request(t, h, http.MethodPost, "/api/v1/provenance/snapshot", body)
	var r2 provenance.SnapshotReceipt
	_ = json.Unmarshal(w2.Body.Bytes(), &r2)
	if r1.SHA256 != r2.SHA256 {
		t.Fatalf("same inputs produced different hashes: %s vs %s", r1.SHA256, r2.SHA256)
	}
	if r1.ComputedAt == "" || r1.Timestamp == "" || r1.Measurements["rmsd"] != "0.00" {
		t.Fatalf("receipt missing independent timestamp/measurements: %+v", r1)
	}
	verifyBody, _ := json.Marshal(map[string]any{"receipt": r1})
	wv := request(t, h, http.MethodPost, "/api/v1/provenance/verify", string(verifyBody))
	requireStatus(t, wv, 200)
	if !decodeMap(t, wv)["valid"].(bool) {
		t.Fatal("original receipt did not verify")
	}
	tampered := r1
	tampered.Inputs.StructureID = "TAMPERED"
	verifyBody, _ = json.Marshal(map[string]any{"receipt": tampered})
	wv = request(t, h, http.MethodPost, "/api/v1/provenance/verify", string(verifyBody))
	if decodeMap(t, wv)["valid"].(bool) != false {
		t.Fatal("tampered input unexpectedly verified")
	}
}

func TestProjectsAndSandboxPolicy(t *testing.T) {
	h, _, _ := testHandler(t, true, false)
	// Protected writes and MCP require a session.
	requireStatus(t, request(t, h, http.MethodGet, "/api/v1/projects", ""), 401)
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/provenance/snapshot", `{"structureId":"x"}`), 401)
	requireStatus(t, request(t, h, http.MethodGet, "/mcp", ""), 401)
	// Anonymous read-only computation remains allowed.
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/decision/evaluate", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1}`), 200)
	// Sandbox disabled by default.
	login := request(t, h, http.MethodPost, "/api/v1/auth/oidc/dev-login", `{"email":"a@example.org","name":"A"}`)
	requireStatus(t, login, 403)

	mgr2 := auth.NewManager(auth.OIDCConfig{Enabled: true, SessionKey: "sandbox-secret", SandboxEnabled: true})
	projects, _ := workspace.NewStore(t.TempDir())
	h2 := New(mgr2, projects, []byte("ok"), "test").Handler()
	login = request(t, h2, http.MethodPost, "/api/v1/auth/oidc/dev-login", `{"email":"a@example.org","name":"A"}`)
	requireStatus(t, login, 200)
	if strings.Contains(login.Body.String(), `"token"`) {
		t.Fatal("dev-login response body must not contain a token")
	}
	var cookie string
	for _, c := range login.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			cookie = c.Value
			if !c.HttpOnly {
				t.Fatal("session cookie must be HttpOnly")
			}
		}
	}
	if cookie == "" {
		t.Fatal("missing session cookie")
	}
	authz := "Bearer " + mustSession(t, mgr2)
	w := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(`{"name":"P1","visibility":"private"}`))
	w.Header.Set("Authorization", authz)
	rr := httptest.NewRecorder()
	h2.ServeHTTP(rr, w)
	requireStatus(t, rr, 201)
	project := decodeMap(t, rr)
	pid, _ := project["id"].(string)
	if pid == "" {
		t.Fatalf("project id missing: %+v", project)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects/switch", strings.NewReader(`{"projectId":"`+pid+`"}`))
	req.Header.Set("Authorization", authz)
	rr = httptest.NewRecorder()
	h2.ServeHTTP(rr, req)
	requireStatus(t, rr, 200)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+pid+"/items", strings.NewReader(`{"kind":"note","title":"T","summary":"S","payload":"{}"}`))
	req.Header.Set("Authorization", authz)
	rr = httptest.NewRecorder()
	h2.ServeHTTP(rr, req)
	requireStatus(t, rr, 201)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+pid+"/items", nil)
	req.Header.Set("Authorization", authz)
	rr = httptest.NewRecorder()
	h2.ServeHTTP(rr, req)
	requireStatus(t, rr, 200)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(`{bad`))
	req.Header.Set("Authorization", authz)
	rr = httptest.NewRecorder()
	h2.ServeHTTP(rr, req)
	requireStatus(t, rr, 400)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/projects/switch", strings.NewReader(`{bad`))
	req.Header.Set("Authorization", authz)
	rr = httptest.NewRecorder()
	h2.ServeHTTP(rr, req)
	requireStatus(t, rr, 400)
	requireStatus(t, request(t, h2, http.MethodPost, "/api/v1/projects/switch", `{"projectId":"missing"}`), 401) // no auth
}

func mustSession(t *testing.T, mgr *auth.Manager) string {
	t.Helper()
	tok, err := mgr.SignSession(auth.LocalUser())
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestMCPInitializeListCallErrorsAndRateLimit(t *testing.T) {
	h, _, srv := testHandler(t, false, false)
	postRPC := func(body string) *httptest.ResponseRecorder {
		return request(t, h, http.MethodPost, "/mcp", body)
	}
	w := postRPC(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	requireStatus(t, w, 200)
	if !strings.Contains(w.Body.String(), `"protocolVersion"`) || !strings.Contains(w.Body.String(), `"13.0.0"`) {
		t.Fatalf("bad initialize result: %s", w.Body.String())
	}
	w = postRPC(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	requireStatus(t, w, 200)
	for _, tool := range []string{"evaluate_mutation", "dms_matrix", "bio_audit", "msa_conservation", "db_registry"} {
		if !strings.Contains(w.Body.String(), tool) {
			t.Fatalf("tools/list missing %s", tool)
		}
	}
	calls := []string{
		`{"name":"evaluate_mutation","arguments":{"mutation":"D110E"}}`,
		`{"name":"dms_matrix","arguments":{"startPos":335,"endPos":340}}`,
		`{"name":"bio_audit","arguments":{}}`,
		`{"name":"msa_conservation","arguments":{"alignment":">a\nACD\n>b\nACD\n"}}`,
		`{"name":"db_registry","arguments":{}}`,
		`{"name":"export_chimerax_cxc","arguments":{}}`,
		`{"name":"tooluniverse_list","arguments":{}}`,
	}
	for i, call := range calls {
		body := `{"jsonrpc":"2.0","id":` + string(rune('0'+i+3)) + `,"method":"tools/call","params":` + call + `}`
		w = postRPC(body)
		requireStatus(t, w, 200)
		if strings.Contains(w.Body.String(), `"code":-3260`) {
			t.Fatalf("MCP call %s failed: %s", call, w.Body.String())
		}
	}
	w = postRPC(`{"jsonrpc":"2.0","id":99,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`)
	if !strings.Contains(w.Body.String(), `-32601`) {
		t.Fatalf("unknown tool must return -32601: %s", w.Body.String())
	}
	w = postRPC(`{"jsonrpc":"2.0","id":100,"method":"no_such_method","params":{}}`)
	if !strings.Contains(w.Body.String(), `-32601`) {
		t.Fatalf("unknown method must return -32601: %s", w.Body.String())
	}
	w = postRPC(`{bad`)
	requireStatus(t, w, 400)

	srv.SetMCPRateLimit(0.0001, 1)
	h = srv.Handler()
	requireStatus(t, postRPC(`{"jsonrpc":"2.0","id":101,"method":"initialize","params":{}}`), 200)
	w = postRPC(`{"jsonrpc":"2.0","id":102,"method":"initialize","params":{}}`)
	requireStatus(t, w, 429)
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("429 response missing Retry-After")
	}
}

func TestOIDCAuthFailureBranches(t *testing.T) {
	h, _, _ := testHandler(t, true, false)
	requireStatus(t, request(t, h, http.MethodGet, "/api/v1/auth/oidc/callback", ""), 400)
	requireStatus(t, request(t, h, http.MethodGet, "/api/v1/auth/oidc/login", ""), 400)
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/auth/logout", ""), 200)
	requireStatus(t, request(t, h, http.MethodGet, "/api/v1/auth/me", ""), 200)
}

// Ensure bytes import remains used if helper bodies are edited.
var _ = bytes.MinRead
