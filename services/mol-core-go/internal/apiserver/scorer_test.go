package apiserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ra3-molstudio/services/mol-core-go/internal/auth"
	"ra3-molstudio/services/mol-core-go/internal/decision"
	"ra3-molstudio/services/mol-core-go/internal/workspace"
)

func TestExternalScorerEndpointsAndGracefulFallback(t *testing.T) {
	store, err := workspace.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := New(auth.NewManager(auth.OIDCConfig{}), store, []byte("<html></html>"), "test")
	h := srv.Handler()

	// 1. Offline default status.
	w := request(t, h, http.MethodGet, "/api/v1/decision/scorer", "")
	requireStatus(t, w, http.StatusOK)
	var status struct {
		ModelVersion     string `json:"modelVersion"`
		ExternalEnabled  bool   `json:"externalEnabled"`
		ExternalProvider string `json:"externalProvider"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.ModelVersion != decision.ModelVersion || status.ExternalEnabled || status.ExternalProvider != "" {
		t.Fatalf("unexpected default scorer status: %+v", status)
	}

	// 2. Active HTTP ESM-2 sidecar.
	esmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"provider":"esm2_t6_8M_UR50D","logOdds":-6.1,"disruptProb":91.2}`))
	}))
	defer esmSrv.Close()
	srv.SetExternalScorer(&decision.HTTPESM2Scorer{
		Endpoint:  esmSrv.URL,
		ModelName: "esm2_t6_8M_UR50D",
		Client:    esmSrv.Client(),
	})

	w = request(t, h, http.MethodGet, "/api/v1/decision/scorer", "")
	requireStatus(t, w, http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.ExternalEnabled || status.ExternalProvider != "http:esm2_t6_8M_UR50D" {
		t.Fatalf("unexpected active scorer status: %+v", status)
	}

	w = request(t, h, http.MethodPost, "/api/v1/decision/evaluate", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0,"plddt":93.6}`)
	requireStatus(t, w, http.StatusOK)
	if w.Header().Get("X-External-Scorer") != "http:esm2_t6_8M_UR50D" {
		t.Fatalf("expected X-External-Scorer header, got %q", w.Header().Get("X-External-Scorer"))
	}
	var dec decision.MutationDecision
	if err := json.Unmarshal(w.Body.Bytes(), &dec); err != nil {
		t.Fatal(err)
	}
	if dec.External == nil || dec.External.DisruptProb != 91.2 {
		t.Fatalf("expected external score in evaluate response, got %+v", dec.External)
	}

	w = request(t, h, http.MethodPost, "/api/v1/decision/evaluate-any", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0,"plddt":93.6}`)
	requireStatus(t, w, http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &dec); err != nil {
		t.Fatal(err)
	}
	if dec.External == nil || dec.External.Provider != "esm2_t6_8M_UR50D" {
		t.Fatalf("expected external score in evaluate-any response, got %+v", dec.External)
	}
	requireStatus(t, request(t, h, http.MethodPost, "/api/v1/decision/evaluate-any", `{"mutation":"BAD","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0}`), http.StatusBadRequest)

	// 3. Failing external scorer degrades gracefully to offline biophysical engine.
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer failSrv.Close()
	srv.SetExternalScorer(&decision.HTTPESM2Scorer{Endpoint: failSrv.URL, Client: failSrv.Client()})

	w = request(t, h, http.MethodPost, "/api/v1/decision/evaluate", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0}`)
	requireStatus(t, w, http.StatusOK)
	if w.Header().Get("X-External-Scorer-Error") == "" {
		t.Fatal("expected X-External-Scorer-Error header on graceful fallback")
	}
	w = request(t, h, http.MethodPost, "/api/v1/decision/evaluate-any", `{"mutation":"D110E","pocketDistAng":5.5,"burialCn10":23,"conservation":1.0}`)
	requireStatus(t, w, http.StatusOK)
	if w.Header().Get("X-External-Scorer-Error") == "" {
		t.Fatal("expected X-External-Scorer-Error header on evaluate-any graceful fallback")
	}
}
