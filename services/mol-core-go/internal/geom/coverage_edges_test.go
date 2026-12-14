package geom

import "testing"

func TestSuperposeCoverageEdges(t *testing.T) {
	if _, err := ComputeSuperposeMetrics(nil, nil); err == nil {
		t.Fatal("expected error for empty point sets")
	}
	if got := aa3To1("MSE"); got != 'M' {
		t.Fatalf("MSE -> %c", got)
	}
	if got := aa3To1("ZZZ"); got != 'X' {
		t.Fatalf("unknown residue -> %c", got)
	}
	if tmD0(5) != 0.5 {
		t.Fatalf("small-length d0 must clamp to 0.5, got %f", tmD0(5))
	}
	if blosum('X', 'A') != 0 || blosum('A', 'Z') != 0 {
		t.Fatal("unknown amino-acid BLOSUM scores must be zero")
	}
	if pairs := needlemanWunsch(nil, []byte("ACD")); pairs != nil {
		t.Fatalf("empty alignment should return no pairs")
	}
	seq := "acdefghiklmnpqrstvwy"
	mobile := make([]Vec3, 20)
	target := make([]Vec3, 20)
	for i := range mobile {
		mobile[i] = Vec3{float64(i) * 3.8, 0, 0}
		target[i] = mobile[i]
	}
	if _, err := ComputeSuperposeMetricsWithSequences(mobile, target, seq, seq); err != nil {
		t.Fatalf("lowercase/unknown sequence handling: %v", err)
	}
}

func TestMoreCoverageBranches(t *testing.T) {
	if got := normalizeAA(0); got != 'X' {
		t.Fatalf("NUL amino acid should normalize to X, got %c", got)
	}
	if pairs := needlemanWunsch([]byte("ACD"), nil); pairs != nil {
		t.Fatal("expected no pairs when target sequence is empty")
	}
	short := []ResidueCA{{AA: 'A', Coord: Vec3{0, 0, 0}}, {AA: 'C', Coord: Vec3{4, 0, 0}}, {AA: 'D', Coord: Vec3{8, 0, 0}}}
	if sig := signatureFor(0, short); len(sig.dists) != 2 {
		t.Fatalf("short signature should contain 2 distances, got %d", len(sig.dists))
	}
	if pairs := fingerprintPairs(short, short); pairs != nil {
		t.Fatal("fingerprint matching requires at least 6 residues")
	}
	h := DetectPocketHBonds(nil, 0)
	if len(h) != 0 {
		t.Fatal("nil atoms should yield no hydrogen bonds")
	}
}
