package qc

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestBioAuditClashesAndOmega(t *testing.T) {
	rawBytes, err := os.ReadFile("../apiserver/data/AF-Q1W5S8.pdb")
	if err != nil {
		t.Fatal(err)
	}
	raw := string(rawBytes)
	normal := RunBioAudit(raw)
	if normal.SevereClashes != 0 || normal.Clashscore != 0 {
		t.Fatalf("expected 0 clashes on AF-Q1W5S8, got severe=%d clashscore=%.1f", normal.SevereClashes, normal.Clashscore)
	}
	if normal.OmegaEvaluated < 350 {
		t.Fatalf("expected >350 omega angles evaluated, got %d", normal.OmegaEvaluated)
	}

	// Synthetic severe clash: collapse residues 120..126 onto residue 110's coordinates
	ca := caCoordinateMap(raw)
	anchor := ca[110]
	clashed := transformATOMLines(raw, func(_ string, resSeq int) bool {
		return resSeq >= 120 && resSeq <= 126
	}, func(_ string, _ int, x, y, z float64) (float64, float64, float64) {
		return anchor[0] + 0.3, anchor[1] + 0.2, anchor[2] + 0.1
	})
	clashRep := RunBioAudit(clashed)
	if clashRep.SevereClashes < 5 || clashRep.Clashscore <= 0 || len(clashRep.ClashPairs) == 0 {
		t.Fatalf("severe steric clashes not detected: severe=%d clashscore=%.1f", clashRep.SevereClashes, clashRep.Clashscore)
	}
	if clashRep.AuthenticityScore >= normal.AuthenticityScore-20 {
		t.Fatalf("expected strong penalty for severe clashes, got %.1f vs %.1f", clashRep.AuthenticityScore, normal.AuthenticityScore)
	}
	t.Logf("PASS clash adversarial: severe=%d clashscore=%.1f score=%.1f verdict=%s",
		clashRep.SevereClashes, clashRep.Clashscore, clashRep.AuthenticityScore, clashRep.Verdict)

	// Synthetic high-confidence cis non-Pro peptide bond (flip CA of res 150 to force |omega| < 90)
	cisPDB := strings.Join([]string{
		fmt.Sprintf("ATOM      1  N   ALA A 100      0.000   0.000   0.000  1.00 95.00           N"),
		fmt.Sprintf("ATOM      2  CA  ALA A 100      1.458   0.000   0.000  1.00 95.00           C"),
		fmt.Sprintf("ATOM      3  C   ALA A 100      2.009   1.420   0.000  1.00 95.00           C"),
		fmt.Sprintf("ATOM      4  N   ALA A 101      3.320   1.550   0.000  1.00 95.00           N"),
		fmt.Sprintf("ATOM      5  CA  ALA A 101      3.800   0.180   0.050  1.00 95.00           C"),
		fmt.Sprintf("ATOM      6  C   ALA A 101      5.250   0.100   0.050  1.00 95.00           C"),
	}, "\n")
	cisRep := RunBioAudit(cisPDB)
	if cisRep.CisNonProPeptides != 1 {
		t.Fatalf("expected 1 cis non-Pro peptide on synthetic cis bond, got %d", cisRep.CisNonProPeptides)
	}
}

func TestDetectPocketsRealStructures(t *testing.T) {
	zmBytes, err := os.ReadFile("../apiserver/data/AF-Q1W5S8.pdb")
	if err != nil {
		t.Fatal(err)
	}
	zmPockets := DetectPocketsFromPDB(string(zmBytes), 3)
	if len(zmPockets) != 3 {
		t.Fatalf("expected 3 detected pockets on AF-Q1W5S8, got %d", len(zmPockets))
	}
	if zmPockets[0].Rank != 1 || zmPockets[0].ResidueCount < 6 || zmPockets[0].DruggabilityScore <= 0 {
		t.Fatalf("invalid top pocket on AF-Q1W5S8: %+v", zmPockets[0])
	}
	t.Logf("PASS AF-Q1W5S8 Top-1 pocket: center=%v res=%d vol=%.1fÅ³ hydro=%.1f%% polar=%.1f%% charged=%.1f%% score=%.3f (%s)",
		zmPockets[0].Center, zmPockets[0].ResidueCount, zmPockets[0].EstVolumeAng3,
		zmPockets[0].HydrophobicRatioPct, zmPockets[0].PolarRatioPct, zmPockets[0].ChargedRatioPct,
		zmPockets[0].DruggabilityScore, zmPockets[0].Grade)

	// Non-ZmRA3 crystal structure 5DXL
	dxlBytes, err := os.ReadFile("../../testdata/5DXL.pdb")
	if err != nil {
		t.Fatal(err)
	}
	dxlPockets := DetectPocketsFromPDB(string(dxlBytes), 3)
	if len(dxlPockets) == 0 {
		t.Fatalf("expected >=1 detected pockets on 5DXL crystal")
	}
	t.Logf("PASS 5DXL Top-1 pocket: center=%v res=%d vol=%.1fÅ³ score=%.3f (%s)",
		dxlPockets[0].Center, dxlPockets[0].ResidueCount, dxlPockets[0].EstVolumeAng3,
		dxlPockets[0].DruggabilityScore, dxlPockets[0].Grade)

	// Too-short input returns nil
	if got := DetectPocketsFromPDB("ATOM      1  CA  ALA A   1       0.000   0.000   0.000  1.00 90.00           C\n", 3); len(got) != 0 {
		t.Fatalf("expected nil for 1-residue input, got %d", len(got))
	}
}
