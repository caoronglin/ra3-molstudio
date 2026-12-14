package decision

import "testing"

func TestEvaluateMutationsV3(t *testing.T) {
	d110e, err := EvaluateAnyMutation("D110E", 23, 4.50, 1.00, false, false)
	if err != nil {
		t.Fatalf("unexpected error for D110E: %v", err)
	}
	if d110e.CatalyticDisruptProb < 90 || d110e.FoldDestabRisk > 35 {
		t.Fatalf("D110E should be catalytic-uncoupled with intact fold, got %+v", d110e)
	}

	a335t, err := EvaluateAnyMutation("A335T", 24, 14.97, 0.891, false, false)
	if err != nil {
		t.Fatalf("unexpected error for A335T: %v", err)
	}
	if a335t.FoldDestabRisk < 80 || a335t.DDGKcalMol < 2.0 {
		t.Fatalf("A335T should be high-risk core destabilizing, got %+v", a335t)
	}

	s24d, err := EvaluateAnyMutation("S68D", 6, 36.86, 0.604, true, false)
	if err != nil {
		t.Fatalf("unexpected error for S68D: %v", err)
	}
	if s24d.FoldDestabRisk > 15 || s24d.DecoupleOpportunity < 85 {
		t.Fatalf("S68D should be safe decoupled target, got %+v", s24d)
	}

	profile := ScanZmRA3Profile()
	if len(profile) != 361 {
		t.Fatalf("expected 361 profile points, got %d", len(profile))
	}

	ranked := RankBreedingTargets(BreedingWeights{Yield: 40, Drought: 35, Safety: 25})
	if len(ranked) != 4 || ranked[0].Mut != "S68D" {
		t.Fatalf("expected S68D ranked first under balanced weights, got %+v", ranked)
	}
}

func TestBLOSUMOrderExposedForGeneratedAssets(t *testing.T) {
	if BLOSUMOrderForWeb() != "ARNDCQEGHILKMFPSTWYV" {
		t.Fatalf("unexpected amino-acid order: %s", BLOSUMOrderForWeb())
	}
}
