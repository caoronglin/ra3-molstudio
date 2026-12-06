package qc

import (
	"os"
	"testing"
)

func TestRunBioAuditRealZmRA3And5DXL(t *testing.T) {
	afBytes, err := os.ReadFile("../apiserver/data/AF-Q1W5S8.pdb")
	if err != nil {
		t.Fatalf("read AF-Q1W5S8.pdb failed: %v", err)
	}
	rep := RunBioAudit(string(afBytes))
	t.Logf("AF-Q1W5S8 BioAudit: res=%d ramaFav=%.1f%% allow=%.1f%% out=%.1f%% pep=%.3fÅ(out=%d) ca=%.3fÅ(breaks=%d) score=%.1f verdict=%s",
		rep.TotalResidues, rep.RamaFavoredPct, rep.RamaAllowedPct, rep.RamaOutlierPct,
		rep.PeptideBondMeanÅ, rep.PeptideBondOutliers, rep.CAContinuityMeanÅ, rep.ChainBreaks,
		rep.AuthenticityScore, rep.Verdict)
	for _, m := range rep.HADMotifs {
		t.Logf("  Motif %s: %s (%s) dist=%.2fÅ [%s]", m.Motif, m.Sequence, m.Range, m.DistToRefÅ, m.Status)
	}
	if rep.TotalResidues != 361 {
		t.Fatalf("expected 361 residues, got %d", rep.TotalResidues)
	}
	if rep.RamaFavoredPct < 90.0 {
		t.Fatalf("expected Rama favored >= 90%%, got %.1f%%", rep.RamaFavoredPct)
	}
	if rep.AuthenticityScore < 90.0 {
		t.Fatalf("expected authenticity score >= 90, got %.1f", rep.AuthenticityScore)
	}

	// Also verify against experimental crystal structure 5DXL.pdb
	xBytes, err := os.ReadFile("../../../../../5DXL.pdb")
	if err == nil {
		xRep := RunBioAudit(string(xBytes))
		t.Logf("5DXL Crystal BioAudit: res=%d ramaFav=%.1f%% pep=%.3fÅ score=%.1f",
			xRep.TotalResidues, xRep.RamaFavoredPct, xRep.PeptideBondMeanÅ, xRep.AuthenticityScore)
		if xRep.RamaFavoredPct < 90.0 {
			t.Fatalf("expected 5DXL Rama favored >= 90%%, got %.1f%%", xRep.RamaFavoredPct)
		}
	}
}
