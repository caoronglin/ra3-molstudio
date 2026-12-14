package apiserver

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestDetectPocketsEndpointAndMCP(t *testing.T) {
	h, _, _ := testHandler(t, false, false)

	// 1. GET rejected with 405
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/qc/detect-pockets", nil)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET, got %d", recGet.Code)
	}

	// 2. POST empty body uses default AF-Q1W5S8 and returns 3 pockets
	reqDef := httptest.NewRequest(http.MethodPost, "/api/v1/qc/detect-pockets", bytes.NewReader([]byte(`{}`)))
	reqDef.Header.Set("Content-Type", "application/json")
	recDef := httptest.NewRecorder()
	h.ServeHTTP(recDef, reqDef)
	if recDef.Code != http.StatusOK {
		t.Fatalf("expected 200 on default detect-pockets, got %d: %s", recDef.Code, recDef.Body.String())
	}
	var resp struct {
		PocketCount int `json:"pocketCount"`
	}
	if err := json.Unmarshal(recDef.Body.Bytes(), &resp); err != nil || resp.PocketCount != 3 {
		t.Fatalf("expected pocketCount=3, got %+v err=%v", resp, err)
	}

	// 3. POST custom 5DXL crystal PDB succeeds
	dxlBytes, err := os.ReadFile("../../testdata/5DXL.pdb")
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"pdb": string(dxlBytes), "topK": 2})
	reqDXL := httptest.NewRequest(http.MethodPost, "/api/v1/qc/detect-pockets", bytes.NewReader(payload))
	reqDXL.Header.Set("Content-Type", "application/json")
	recDXL := httptest.NewRecorder()
	h.ServeHTTP(recDXL, reqDXL)
	if recDXL.Code != http.StatusOK {
		t.Fatalf("expected 200 on 5DXL detect-pockets, got %d: %s", recDXL.Code, recDXL.Body.String())
	}

	// 4. POST invalid tiny PDB returns 400
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/qc/detect-pockets", bytes.NewReader([]byte(`{"pdb":"ATOM      1  CA  ALA A   1       0.000   0.000   0.000  1.00 90.00           C\n"}`)))
	reqBad.Header.Set("Content-Type", "application/json")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on tiny PDB, got %d", recBad.Code)
	}

	// 5. MCP tools/call detect_pockets works
	mcpReq := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"detect_pockets","arguments":{"topK":2}}}`)))
	mcpReq.Header.Set("Content-Type", "application/json")
	mcpRec := httptest.NewRecorder()
	h.ServeHTTP(mcpRec, mcpReq)
	if mcpRec.Code != http.StatusOK || !bytes.Contains(mcpRec.Body.Bytes(), []byte("druggabilityScore")) {
		t.Fatalf("expected MCP detect_pockets 200 with druggabilityScore, got %d: %s", mcpRec.Code, mcpRec.Body.String())
	}
}
