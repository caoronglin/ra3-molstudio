package decision

import (
	"errors"
	"strings"
	"testing"
)

type stubExternalScorer struct {
	name string
	res  ExternalScore
	err  error
}

func (s stubExternalScorer) Name() string { return s.name }
func (s stubExternalScorer) Score(MutationInput) (ExternalScore, error) {
	return s.res, s.err
}

func TestBiophysicalV2FirstPrinciplesInvariants(t *testing.T) {
	// 1. Zero-perturbation invariant on synonymous substitution (wt == mt)
	syn, err := EvaluateZmRA3Mutation("A335A")
	if err != nil {
		t.Fatal(err)
	}
	if syn.DDGKcalMol != 0 || syn.Biophysical.SubSeverity != 0 || syn.Biophysical.CatalyticChemMod != 0 || syn.ModelVersion != ModelVersion {
		t.Fatalf("synonymous mutation violated zero-perturbation invariant: %+v", syn)
	}

	// 2. Pace & Scholtz (1998) helix-breaker penalty: Proline insertion has strong positive HelixPropensityDDG
	proMut, err := EvaluateZmRA3Mutation("I302P")
	if err != nil {
		t.Fatal(err)
	}
	if proMut.Biophysical.HelixPropensityDDG <= 1.0 || proMut.ClassCode != "Core_Destabilizing" {
		t.Fatalf("expected strong Pace-Scholtz proline helix penalty, got %+v", proMut.Biophysical)
	}

	// 3. Eriksson et al. (1992) asymmetric volume penalty: overpacking (+dV) > cavity (-dV) at identical burial
	overpack := EvaluateMutation(MutationInput{Mutation: "A200W", BurialCN10: 22, PocketDistAng: 20, Conservation: 0.8})
	cavity := EvaluateMutation(MutationInput{Mutation: "W200A", BurialCN10: 22, PocketDistAng: 20, Conservation: 0.8})
	if overpack.Biophysical.AsymmetricVolDDG <= cavity.Biophysical.AsymmetricVolDDG {
		t.Fatalf("expected steric overpacking DDG (%.2f) > cavity DDG (%.2f)",
			overpack.Biophysical.AsymmetricVolDDG, cavity.Biophysical.AsymmetricVolDDG)
	}

	// 4. Catalytic functional-group preservation: T112S (hydroxyl conserved) < T112A, while primary D110E stays high
	t112s, _ := EvaluateZmRA3Mutation("T112S")
	t112a, _ := EvaluateZmRA3Mutation("T112A")
	d110e, _ := EvaluateZmRA3Mutation("D110E")
	if t112s.Biophysical.CatalyticChemMod >= 1.0 || t112s.CatalyticDisruptProb >= t112a.CatalyticDisruptProb {
		t.Fatalf("expected T112S chemMod<1 and catProb<T112A, got T112S=%.1f (mod=%.2f) vs T112A=%.1f",
			t112s.CatalyticDisruptProb, t112s.Biophysical.CatalyticChemMod, t112a.CatalyticDisruptProb)
	}
	if d110e.Biophysical.CatalyticChemMod != 1.0 || d110e.ClassCode != "Catalytic_Uncoupled" {
		t.Fatalf("expected primary catalytic D110E unmodulated Catalytic_Uncoupled, got %+v", d110e)
	}

	// 5. ExternalScorer pluggable interface
	in := MutationInput{Mutation: "D110E", BurialCN10: 23, PocketDistAng: 5.5, Conservation: 1.0}
	baseOnly, extNil, err := EvaluateWithExternal(in, nil)
	if err != nil || extNil != nil || baseOnly.ModelVersion != ModelVersion {
		t.Fatalf("nil external scorer failed: err=%v ext=%v", err, extNil)
	}
	fused, extOut, err := EvaluateWithExternal(in, stubExternalScorer{
		name: "local-esm2",
		res:  ExternalScore{LogOdds: -4.2, DisruptProb: 91.5},
	})
	if err != nil || extOut == nil || extOut.Provider != "local-esm2" || !strings.Contains(fused.DescriptorSource, "ext:local-esm2") {
		t.Fatalf("external scorer fusion failed: fused=%+v ext=%+v err=%v", fused.DescriptorSource, extOut, err)
	}
	_, _, errFail := EvaluateWithExternal(in, stubExternalScorer{name: "broken", err: errors.New("timeout")})
	if errFail == nil {
		t.Fatalf("expected error from failing external scorer")
	}
}
