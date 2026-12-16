package decision

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestModelParamsValidationAndLoad(t *testing.T) {
	def := DefaultModelParams()
	if err := def.Validate(); err != nil {
		t.Fatalf("DefaultModelParams must be valid: %v", err)
	}

	// Verify invalid physical bounds are rejected.
	cases := []func(*ModelParams){
		func(p *ModelParams) { p.StericVolRate = 0.01 },
		func(p *ModelParams) { p.CoreFoldThresh = 30.0 },
		func(p *ModelParams) { p.BurialCapCN10 = 0 },
		func(p *ModelParams) { p.CavityBase = 1.2 },
		func(p *ModelParams) { p.BurialSevFloor = -0.1 },
		func(p *ModelParams) { p.CatModHydroxyl = 1.5 },
	}
	for i, mutate := range cases {
		bad := def
		mutate(&bad)
		if err := bad.Validate(); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}

	// Round-trip JSON load + error branches.
	dir := t.TempDir()
	path := filepath.Join(dir, "params.json")
	raw, err := json.MarshalIndent(def, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadModelParams(path)
	if err != nil {
		t.Fatalf("LoadModelParams failed: %v", err)
	}
	if loaded != def {
		t.Fatalf("loaded params mismatch: got %+v want %+v", loaded, def)
	}
	if _, err := LoadModelParams(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected error for missing params file")
	}
	badJSON := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(badJSON, []byte("{bad"), 0o644)
	if _, err := LoadModelParams(badJSON); err == nil {
		t.Fatal("expected error for malformed params json")
	}
	badVal := def
	badVal.BurialCapCN10 = -5
	badValRaw, _ := json.Marshal(badVal)
	badValPath := filepath.Join(dir, "bad_val.json")
	_ = os.WriteFile(badValPath, badValRaw, 0o644)
	if _, err := LoadModelParams(badValPath); err == nil {
		t.Fatal("expected validation error from LoadModelParams")
	}
}

func TestLearnedScorerLinearAndMLPRoundTrip(t *testing.T) {
	nFeat := len(CanonicalFeatureNames)
	classes := []string{"Core_Destabilizing", "Catalytic_Uncoupled", "Decoupled_Editing_Target", "Moderate_or_Neutral"}
	mean := make([]float64, nFeat)
	std := make([]float64, nFeat)
	for i := range std {
		std[i] = 1.0
	}
	std[0] = 0.0 // exercise zero-std guard

	// Exercise ExtractFeatureVector across IDR, NLS, and catalytic sites.
	fvIDR := ExtractFeatureVector(MutationInput{Mutation: "S68D", BurialCN10: 6, PocketDistAng: 32.0, Conservation: 0.4, InIDR: true})
	fvNLS := ExtractFeatureVector(MutationInput{Mutation: "K351A", BurialCN10: 8, PocketDistAng: 28.0, Conservation: 0.5, InNLS: true})
	fvCat := ExtractFeatureVector(MutationInput{Mutation: "D110E", BurialCN10: 23, PocketDistAng: 5.5, Conservation: 1.0})
	if fvIDR[3] != 1.0 || fvNLS[4] != 1.0 || fvCat[5] != 1.0 || fvCat[6] != 1.0 {
		t.Fatalf("unexpected binary indicator features: idr=%v nls=%v cat=%v", fvIDR[3], fvNLS[4], fvCat[5:7])
	}

	// 1. Linear softmax artifact.
	wLin := make([][]float64, nFeat)
	for i := range wLin {
		wLin[i] = []float64{0.05, 0.02, -0.04, -0.01}
	}
	linArt := LearnedModelArtifact{
		SchemaVersion: "1.0.0",
		ModelName:     "zmra3_linear_v1",
		Architecture:  "linear_softmax",
		Classes:       classes,
		FeatureNames:  CanonicalFeatureNames,
		FeatureMean:   mean,
		FeatureStd:    std,
		W1:            wLin,
		B1:            []float64{0.1, 0.2, -0.1, 0.0},
	}

	dir := t.TempDir()
	linPath := filepath.Join(dir, "linear_weights.json")
	raw, _ := json.Marshal(linArt)
	if err := os.WriteFile(linPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	scorer, err := LoadLearnedScorer(linPath)
	if err != nil {
		t.Fatalf("LoadLearnedScorer(linear) failed: %v", err)
	}
	if scorer.Name() != "learned:zmra3_linear_v1" {
		t.Fatalf("unexpected scorer name: %s", scorer.Name())
	}
	in := MutationInput{Mutation: "A335T", BurialCN10: 24, PocketDistAng: 19.53, Conservation: 0.891}
	cls, probs, dp := scorer.PredictProba(in)
	if cls == "" || len(probs) != 4 || dp < 0 || dp > 100 {
		t.Fatalf("unexpected linear prediction: cls=%s probs=%v dp=%.1f", cls, probs, dp)
	}
	es, err := scorer.Score(in)
	if err != nil || es.Provider != "learned:zmra3_linear_v1" {
		t.Fatalf("Score(linear) failed: %+v err=%v", es, err)
	}

	// 2. MLP ReLU artifact + default Name fallback + ExternalScorerFromEnv activation.
	hidden := 4
	w1 := make([][]float64, nFeat)
	for i := range w1 {
		w1[i] = []float64{0.02, -0.05, 0.03, -0.01}
	}
	w2 := make([][]float64, hidden)
	for i := range w2 {
		w2[i] = []float64{0.5, 0.2, -0.3, -0.1}
	}
	mlpArt := LearnedModelArtifact{
		SchemaVersion: "1.0.0",
		ModelName:     "",
		Architecture:  "mlp_relu",
		Classes:       classes,
		FeatureNames:  CanonicalFeatureNames,
		FeatureMean:   mean,
		FeatureStd:    std,
		W1:            w1,
		B1:            []float64{0.1, -0.5, 0.1, 0.1},
		W2:            w2,
		B2:            []float64{0.0, 0.1, 0.0, -0.1},
		DisruptMask:   []float64{1, 1, 0, 0},
	}
	mlpPath := filepath.Join(dir, "mlp_weights.json")
	raw, _ = json.Marshal(mlpArt)
	if err := os.WriteFile(mlpPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MOLSTUDIO_LEARNED_MODEL", mlpPath)
	t.Setenv("MOLSTUDIO_ESM2_HTTP_URL", "")
	envScorer := ExternalScorerFromEnv()
	if envScorer == nil || envScorer.Name() != "learned:mlp_relu" {
		t.Fatalf("expected LearnedScorer from env, got %T (%v)", envScorer, envScorer)
	}
	if _, err := envScorer.Score(in); err != nil {
		t.Fatalf("MLP env scorer failed: %v", err)
	}

	// 3. Invalid artifact shapes and file errors.
	if _, err := LoadLearnedScorer(filepath.Join(dir, "nope.json")); err == nil {
		t.Fatal("expected missing file error")
	}
	badJSON := filepath.Join(dir, "bad_learned.json")
	_ = os.WriteFile(badJSON, []byte("{bad"), 0o644)
	if _, err := LoadLearnedScorer(badJSON); err == nil {
		t.Fatal("expected json decode error")
	}

	invalidArts := []LearnedModelArtifact{
		func() LearnedModelArtifact { a := linArt; a.Architecture = "transformer"; return a }(),
		func() LearnedModelArtifact { a := linArt; a.FeatureNames = []string{"wrong"}; return a }(),
		func() LearnedModelArtifact {
			a := linArt
			fn := append([]string(nil), CanonicalFeatureNames...)
			fn[0] = "renamed"
			a.FeatureNames = fn
			return a
		}(),
		func() LearnedModelArtifact { a := linArt; a.Classes = []string{"only_one"}; return a }(),
		func() LearnedModelArtifact { a := linArt; a.FeatureMean = []float64{0}; return a }(),
		func() LearnedModelArtifact { a := linArt; a.W1 = nil; return a }(),
		func() LearnedModelArtifact { a := linArt; a.B1 = []float64{0}; return a }(),
		func() LearnedModelArtifact {
			a := linArt
			w := append([][]float64(nil), wLin...)
			w[0] = []float64{1}
			a.W1 = w
			return a
		}(),
		func() LearnedModelArtifact {
			a := mlpArt
			w := append([][]float64(nil), w1...)
			w[0] = []float64{1}
			a.W1 = w
			return a
		}(),
		func() LearnedModelArtifact { a := mlpArt; a.W2 = nil; return a }(),
		func() LearnedModelArtifact {
			a := mlpArt
			w := append([][]float64(nil), w2...)
			w[0] = []float64{1}
			a.W2 = w
			return a
		}(),
	}
	for i, art := range invalidArts {
		if err := art.Validate(); err == nil {
			t.Fatalf("invalidArt[%d]: expected validation error", i)
		}
	}
	if _, err := (&LearnedScorer{Artifact: invalidArts[0]}).Score(in); err == nil {
		t.Fatal("expected Score() to reject invalid artifact")
	}
}
