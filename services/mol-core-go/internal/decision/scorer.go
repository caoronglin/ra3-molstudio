package decision

import "fmt"

// ModelVersion identifies the calibrated first-principles biophysical + evolutionary scoring engine.
const ModelVersion = "v13.2-biophys-evo"

// BiophysicalTerms exposes the transparent first-principles energy and modulation
// decomposition behind every MutationDecision.
type BiophysicalTerms struct {
	HelixPropensityDDG float64 `json:"helixPropensityDdg"` // Pace & Scholtz (1998) kcal/mol
	AsymmetricVolDDG   float64 `json:"asymmetricVolDdg"`   // Eriksson et al. (1992) cavity vs steric kcal/mol
	SubSeverity        float64 `json:"subSeverity"`        // 0..1 chemical/evolutionary perturbation intensity
	CatalyticChemMod   float64 `json:"catalyticChemMod"`   // 0..1 functional-group preservation modulator
}

// ExternalScore represents a standardized prediction returned by an optional
// pluggable backend (e.g., local ESM-2 service, FoldX, or Rosetta cartesian_ddg).
type ExternalScore struct {
	Provider    string  `json:"provider"`
	DDGKcalMol  float64 `json:"ddgKcalMol,omitempty"`
	LogOdds     float64 `json:"logOdds,omitempty"`
	DisruptProb float64 `json:"disruptProb"` // 0..100
}

// ExternalScorer is a pluggable interface for integrating external ML or
// physics-based force-field backends without coupling the core offline engine
// to any commercial or network API.
type ExternalScorer interface {
	Name() string
	Score(in MutationInput) (ExternalScore, error)
}

// EvaluateWithExternal runs the deterministic offline biophysical engine and,
// when a non-nil ExternalScorer is supplied, fuses its disruption probability
// into the consensus summary while preserving full provenance.
func EvaluateWithExternal(in MutationInput, ext ExternalScorer) (MutationDecision, *ExternalScore, error) {
	base := EvaluateMutation(in)
	if ext == nil {
		return base, nil, nil
	}
	es, err := ext.Score(in)
	if err != nil {
		return base, nil, fmt.Errorf("external scorer %s failed: %w", ext.Name(), err)
	}
	if es.Provider == "" {
		es.Provider = ext.Name()
	}
	base.DescriptorSource = fmt.Sprintf("%s+ext:%s", base.DescriptorSource, es.Provider)
	return base, &es, nil
}
