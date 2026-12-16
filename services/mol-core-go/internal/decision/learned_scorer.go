package decision

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
)

// CanonicalFeatureNames lists the 16 standardized biophysical & evolutionary
// features shared bit-for-bit between the Python training framework and Go
// zero-CGO inference runtime.
var CanonicalFeatureNames = []string{
	"burial_cn10",
	"pocket_dist_ang",
	"conservation",
	"in_idr",
	"in_nls",
	"is_catalytic_motif",
	"is_primary_catalytic",
	"blosum62",
	"grantham_dist",
	"delta_volume_a3",
	"delta_hydro",
	"delta_charge",
	"helix_propensity_ddg",
	"asymmetric_vol_ddg",
	"sub_severity",
	"catalytic_chem_mod",
}

// ExtractFeatureVector computes the 16-dimensional feature vector for a
// mutation input using the deterministic biophysical descriptors.
func ExtractFeatureVector(in MutationInput) []float64 {
	base := EvaluateMutation(in)
	inIDR := 0.0
	if in.InIDR {
		inIDR = 1.0
	}
	inNLS := 0.0
	if in.InNLS {
		inNLS = 1.0
	}
	isCat := 0.0
	if isCanonicalCatalyticSite(base.Position) {
		isCat = 1.0
	}
	isPrimCat := 0.0
	if isPrimaryCatalyticResidue(base.Position) {
		isPrimCat = 1.0
	}
	return []float64{
		float64(in.BurialCN10),
		in.PocketDistAng,
		in.Conservation,
		inIDR,
		inNLS,
		isCat,
		isPrimCat,
		float64(base.BLOSUM62),
		base.GranthamDist,
		base.DeltaVolumeA3,
		base.DeltaHydro,
		base.DeltaCharge,
		base.Biophysical.HelixPropensityDDG,
		base.Biophysical.AsymmetricVolDDG,
		base.Biophysical.SubSeverity,
		base.Biophysical.CatalyticChemMod,
	}
}

// LearnedModelArtifact is the portable JSON format exported by
// scripts/train_decision_model.py and executed natively in Go (CGO_ENABLED=0).
type LearnedModelArtifact struct {
	SchemaVersion string      `json:"schemaVersion"`
	ModelName     string      `json:"modelName"`
	Architecture  string      `json:"architecture"` // "linear_softmax" or "mlp_relu"
	Classes       []string    `json:"classes"`
	FeatureNames  []string    `json:"featureNames"`
	FeatureMean   []float64   `json:"featureMean"`
	FeatureStd    []float64   `json:"featureStd"`
	W1            [][]float64 `json:"w1"`           // [inDim][outDim or hiddenDim]
	B1            []float64   `json:"b1"`           // [outDim or hiddenDim]
	W2            [][]float64 `json:"w2,omitempty"` // [hiddenDim][outDim] for mlp_relu
	B2            []float64   `json:"b2,omitempty"` // [outDim] for mlp_relu
	DisruptMask   []float64   `json:"disruptMask"`  // 1.0 for disruptive classes, 0.0 for neutral
}

// LearnedScorer runs a trained linear or 2-layer MLP classifier exported from
// the Python training framework directly inside Go with zero CGO or Python
// runtime dependency.
type LearnedScorer struct {
	Artifact LearnedModelArtifact
}

// LoadLearnedScorer reads and validates a model_weights.json file.
func LoadLearnedScorer(path string) (*LearnedScorer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read learned model %s: %w", path, err)
	}
	var art LearnedModelArtifact
	if err := json.Unmarshal(raw, &art); err != nil {
		return nil, fmt.Errorf("decode learned model %s: %w", path, err)
	}
	if err := art.Validate(); err != nil {
		return nil, fmt.Errorf("invalid learned model %s: %w", path, err)
	}
	return &LearnedScorer{Artifact: art}, nil
}

// Validate checks tensor shapes and feature alignment before inference.
func (a LearnedModelArtifact) Validate() error {
	if len(a.FeatureNames) != len(CanonicalFeatureNames) {
		return fmt.Errorf("expected %d features, got %d", len(CanonicalFeatureNames), len(a.FeatureNames))
	}
	for i, name := range CanonicalFeatureNames {
		if a.FeatureNames[i] != name {
			return fmt.Errorf("feature[%d] mismatch: got %q want %q", i, a.FeatureNames[i], name)
		}
	}
	nFeat := len(a.FeatureNames)
	nCls := len(a.Classes)
	if nCls < 2 {
		return fmt.Errorf("expected >= 2 classes, got %d", nCls)
	}
	if len(a.FeatureMean) != nFeat || len(a.FeatureStd) != nFeat {
		return fmt.Errorf("feature normalization length mismatch")
	}
	if len(a.W1) != nFeat || len(a.B1) == 0 {
		return fmt.Errorf("w1/b1 shape mismatch")
	}
	switch a.Architecture {
	case "linear_softmax":
		if len(a.B1) != nCls {
			return fmt.Errorf("linear_softmax b1 len %d != classes %d", len(a.B1), nCls)
		}
		for i, row := range a.W1 {
			if len(row) != nCls {
				return fmt.Errorf("w1[%d] len %d != %d", i, len(row), nCls)
			}
		}
	case "mlp_relu":
		hidden := len(a.B1)
		for i, row := range a.W1 {
			if len(row) != hidden {
				return fmt.Errorf("w1[%d] len %d != hidden %d", i, len(row), hidden)
			}
		}
		if len(a.W2) != hidden || len(a.B2) != nCls {
			return fmt.Errorf("w2/b2 shape mismatch for hidden=%d classes=%d", hidden, nCls)
		}
		for i, row := range a.W2 {
			if len(row) != nCls {
				return fmt.Errorf("w2[%d] len %d != %d", i, len(row), nCls)
			}
		}
	default:
		return fmt.Errorf("unsupported architecture %q", a.Architecture)
	}
	return nil
}

// Name returns the provenance identifier for this learned model.
func (s *LearnedScorer) Name() string {
	name := strings.TrimSpace(s.Artifact.ModelName)
	if name == "" {
		name = s.Artifact.Architecture
	}
	return "learned:" + name
}

// PredictProba returns the class probability distribution and predicted class.
func (s *LearnedScorer) PredictProba(in MutationInput) (string, map[string]float64, float64) {
	a := s.Artifact
	x := ExtractFeatureVector(in)
	z := make([]float64, len(x))
	for i := range x {
		std := a.FeatureStd[i]
		if std < 1e-8 {
			std = 1.0
		}
		z[i] = (x[i] - a.FeatureMean[i]) / std
	}

	var logits []float64
	if a.Architecture == "linear_softmax" {
		logits = matVecAdd(z, a.W1, a.B1)
	} else {
		h := matVecAdd(z, a.W1, a.B1)
		for i := range h {
			if h[i] < 0 {
				h[i] = 0
			}
		}
		logits = matVecAdd(h, a.W2, a.B2)
	}

	probs := softmaxSlice(logits)
	bestIdx := 0
	probMap := make(map[string]float64, len(a.Classes))
	disruptProb := 0.0
	for i, cls := range a.Classes {
		probMap[cls] = math.Round(probs[i]*10000) / 10000
		if probs[i] > probs[bestIdx] {
			bestIdx = i
		}
		if i < len(a.DisruptMask) {
			disruptProb += probs[i] * a.DisruptMask[i]
		} else if cls == "Core_Destabilizing" || cls == "Catalytic_Uncoupled" {
			disruptProb += probs[i]
		}
	}
	return a.Classes[bestIdx], probMap, clamp(disruptProb*100.0, 0, 100)
}

// Score implements ExternalScorer for seamless integration with EvaluateWithExternal
// and apiserver.
func (s *LearnedScorer) Score(in MutationInput) (ExternalScore, error) {
	if err := s.Artifact.Validate(); err != nil {
		return ExternalScore{}, err
	}
	_, _, disruptProb := s.PredictProba(in)
	// Convert probability to an equivalent log-odds score (negative = deleterious).
	p := math.Min(0.999, math.Max(0.001, disruptProb/100.0))
	logOdds := math.Round((math.Log((1.0-p)/p))*1000) / 1000
	return ExternalScore{
		Provider:    s.Name(),
		LogOdds:     logOdds,
		DisruptProb: disruptProb,
	}, nil
}

func matVecAdd(x []float64, w [][]float64, b []float64) []float64 {
	out := make([]float64, len(b))
	copy(out, b)
	for i, xi := range x {
		row := w[i]
		for j, wij := range row {
			out[j] += xi * wij
		}
	}
	return out
}

func softmaxSlice(logits []float64) []float64 {
	maxV := logits[0]
	for _, v := range logits[1:] {
		if v > maxV {
			maxV = v
		}
	}
	out := make([]float64, len(logits))
	sum := 0.0
	for i, v := range logits {
		e := math.Exp(v - maxV)
		out[i] = e
		sum += e
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}
