package decision

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestLogOddsToDisruptProbMonotonic(t *testing.T) {
	neutral := LogOddsToDisruptProb(0.0)
	moderate := LogOddsToDisruptProb(-2.5)
	deleterious := LogOddsToDisruptProb(-6.5)
	if !(neutral < moderate && moderate < deleterious) {
		t.Fatalf("expected monotonic increase: neutral=%.1f moderate=%.1f deleterious=%.1f", neutral, moderate, deleterious)
	}
	if moderate < 49.5 || moderate > 50.5 {
		t.Fatalf("expected midpoint ~50.0 at logOdds=-2.5, got %.1f", moderate)
	}
	if deleterious < 90.0 {
		t.Fatalf("expected strongly deleterious >= 90.0, got %.1f", deleterious)
	}
}

func TestHTTPESM2ScorerSuccessAndAuth(t *testing.T) {
	var gotAuth string
	var gotReq externalScoreRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"provider":"esm2_t33_650M","logOdds":-6.2,"ddgKcalMol":2.4}`))
	}))
	defer srv.Close()

	scorer := &HTTPESM2Scorer{
		Endpoint:  srv.URL,
		ModelName: "esm2_t33_650M",
		APIKey:    "test-secret",
		Client:    srv.Client(),
	}
	if scorer.Name() != "http:esm2_t33_650M" {
		t.Fatalf("unexpected Name(): %s", scorer.Name())
	}

	res, es, err := EvaluateWithExternal(MutationInput{
		Mutation: "D110E", PocketDistAng: 5.5, BurialCN10: 23, Conservation: 1.0,
	}, scorer)
	if err != nil {
		t.Fatalf("EvaluateWithExternal failed: %v", err)
	}
	if gotAuth != "Bearer test-secret" {
		t.Fatalf("expected Bearer auth header, got %q", gotAuth)
	}
	if gotReq.Mutation != "D110E" || len(gotReq.Sequence) != 361 {
		t.Fatalf("unexpected request payload: mut=%s seqLen=%d", gotReq.Mutation, len(gotReq.Sequence))
	}
	if es == nil || res.External == nil || es.Provider != "esm2_t33_650M" || es.DisruptProb < 85 {
		t.Fatalf("unexpected external score: %+v", es)
	}
	if !strings.Contains(res.DescriptorSource, "+ext:esm2_t33_650M") {
		t.Fatalf("expected provenance tag in DescriptorSource, got %s", res.DescriptorSource)
	}
}

func TestHTTPESM2ScorerErrors(t *testing.T) {
	if _, err := (&HTTPESM2Scorer{}).Score(MutationInput{Mutation: "D110E"}); err == nil {
		t.Fatal("expected error on empty endpoint")
	}
	badStatus := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream overloaded", http.StatusServiceUnavailable)
	}))
	defer badStatus.Close()
	if _, err := (&HTTPESM2Scorer{Endpoint: badStatus.URL, Client: badStatus.Client()}).Score(MutationInput{Mutation: "D110E"}); err == nil {
		t.Fatal("expected error on HTTP 503")
	}

	badJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"provider":"esm2"}`))
	}))
	defer badJSON.Close()
	if _, err := (&HTTPESM2Scorer{Endpoint: badJSON.URL, Client: badJSON.Client()}).Score(MutationInput{Mutation: "D110E"}); err == nil {
		t.Fatal("expected error when both disruptProb and logOdds are missing")
	}

	errField := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"invalid sequence"}`))
	}))
	defer errField.Close()
	if _, err := (&HTTPESM2Scorer{Endpoint: errField.URL, Client: errField.Client()}).Score(MutationInput{Mutation: "D110E"}); err == nil {
		t.Fatal("expected error when response contains error field")
	}
}

func TestLocalONNXESM2ScorerAndEvaluateAny(t *testing.T) {
	if _, err := (&LocalONNXESM2Scorer{}).Score(MutationInput{Mutation: "D110E"}); err == nil {
		t.Fatal("expected error on empty command")
	}
	if runtime.GOOS == "windows" {
		t.Skip("sh stub test runs on unix")
	}
	scorer := &LocalONNXESM2Scorer{
		Command:   "sh",
		Args:      []string{"-c", `cat >/dev/null; printf '{"logOdds":-5.8,"disruptProb":89.5}'`},
		ModelName: "esm2_t6_onnx",
	}
	if scorer.Name() != "onnx:esm2_t6_onnx" {
		t.Fatalf("unexpected Name(): %s", scorer.Name())
	}
	plddt := 93.6
	res, err := EvaluateAnyMutationWithExternal("D110E", 23, 5.5, 1.0, false, false, &plddt, scorer)
	if err != nil {
		t.Fatalf("EvaluateAnyMutationWithExternal failed: %v", err)
	}
	if res.Position != 110 || res.External == nil || res.External.DisruptProb != 89.5 || res.External.Provider != "onnx:esm2_t6_onnx" {
		t.Fatalf("unexpected decision with ONNX scorer: %+v (ext=%+v)", res, res.External)
	}

	failScorer := &LocalONNXESM2Scorer{
		Command: "sh",
		Args:    []string{"-c", "echo boom >&2; exit 2"},
	}
	if _, err := failScorer.Score(MutationInput{Mutation: "D110E"}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected stderr error message, got %v", err)
	}
}

func TestExternalScorerFromEnv(t *testing.T) {
	t.Setenv("MOLSTUDIO_ESM2_HTTP_URL", "")
	t.Setenv("MOLSTUDIO_ESM2_ONNX_CMD", "")
	t.Setenv("MOLSTUDIO_ESM2_ONNX_MODEL", "")
	if got := ExternalScorerFromEnv(); got != nil {
		t.Fatalf("expected nil when env unset, got %T", got)
	}

	t.Setenv("MOLSTUDIO_ESM2_HTTP_URL", "http://127.0.0.1:8088/score")
	t.Setenv("MOLSTUDIO_ESM2_MODEL", "esm2_t12")
	got := ExternalScorerFromEnv()
	if _, ok := got.(*HTTPESM2Scorer); !ok || got.Name() != "http:esm2_t12" {
		t.Fatalf("expected HTTPESM2Scorer, got %T (%v)", got, got)
	}

	t.Setenv("MOLSTUDIO_ESM2_HTTP_URL", "")
	t.Setenv("MOLSTUDIO_ESM2_ONNX_MODEL", "/models/esm2.onnx")
	got = ExternalScorerFromEnv()
	if _, ok := got.(*LocalONNXESM2Scorer); !ok {
		t.Fatalf("expected LocalONNXESM2Scorer from MODEL, got %T", got)
	}

	t.Setenv("MOLSTUDIO_ESM2_ONNX_CMD", "python3 custom_runner.py")
	got = ExternalScorerFromEnv()
	if s, ok := got.(*LocalONNXESM2Scorer); !ok || s.Command != "python3" {
		t.Fatalf("expected LocalONNXESM2Scorer from CMD, got %T", got)
	}
}
