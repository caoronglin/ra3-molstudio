package qc

import "testing"

func TestAnalyzeDruggabilityExplicitPocket(t *testing.T) {
	atoms := make([]CA, 20)
	names := make([]string, 20)
	for i := range atoms {
		atoms[i] = CA{ResSeq: i + 1, X: float64(i % 5), Y: float64(i / 5), Z: 0}
		if i%2 == 0 {
			names[i] = "ALA"
		} else {
			names[i] = "SER"
		}
	}
	rep := AnalyzeDruggability(atoms, names, [3]float64{2, 2, 0}, 11.5)
	if rep.TotalResidues != 20 || rep.PocketResidues == 0 || rep.EstVolumeAng3 <= 0 {
		t.Fatalf("unexpected druggability report: %+v", rep)
	}
	if rep.HelixPct+rep.StrandPct+rep.CoilPct < 99.9 {
		t.Fatalf("secondary-structure percentages do not sum to 100: %+v", rep)
	}
	if distCA(atoms[0], atoms[1]) != 1 {
		t.Fatal("distCA mismatch")
	}
	if !isHydrophobicRes("VAL") || isHydrophobicRes("ASP") {
		t.Fatal("hydrophobic classification mismatch")
	}
	empty := AnalyzeDruggability(nil, nil, [3]float64{}, 0)
	if empty.TotalResidues != 0 {
		t.Fatal("empty input should return zero report")
	}
}
