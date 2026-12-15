package decision

import (
	"fmt"
	"math"
	"strings"
)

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
// when a non-nil ExternalScorer is supplied, attaches its score and provenance
// to the returned MutationDecision.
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
	base.External = &es
	return base, &es, nil
}

// EvaluateAnyMutationWithExternal evaluates an explicit-descriptor mutation and,
// when ext is non-nil, augments it with the external scorer output.
func EvaluateAnyMutationWithExternal(code string, cn10 int, pocketDist, cons float64, inIDR, inNLS bool, plddt *float64, ext ExternalScorer) (MutationDecision, error) {
	wt, pos, mt, err := ParseMutationCode(code)
	if err != nil {
		return MutationDecision{}, err
	}
	p1, p2 := AATable[wt], AATable[mt]
	in := MutationInput{
		Mutation:      strings.ToUpper(strings.TrimSpace(code)),
		PocketDistAng: pocketDist,
		BurialCN10:    cn10,
		Conservation:  cons,
		DeltaVolumeA3: math.Round((p2.Volume-p1.Volume)*10) / 10,
		DeltaHydro:    math.Round((p2.Hydropathy-p1.Hydropathy)*100) / 100,
		DeltaCharge:   math.Round((p2.Charge-p1.Charge)*10) / 10,
		InIDR:         inIDR,
		InNLS:         inNLS,
		PLDDT:         plddt,
	}
	res, _, extErr := EvaluateWithExternal(in, ext)
	res.Position = pos
	return res, extErr
}
