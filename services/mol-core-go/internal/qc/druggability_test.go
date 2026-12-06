package qc

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestAnalyzeDruggabilityRealZmRA3PDB(t *testing.T) {
	f, err := os.Open("../../../../../AF-Q1W5S8.pdb")
	if err != nil {
		t.Skipf("workspace AF-Q1W5S8.pdb not present: %v", err)
	}
	defer f.Close()

	var atoms []CA
	var names []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if len(line) >= 54 && strings.HasPrefix(line, "ATOM  ") && strings.TrimSpace(line[12:16]) == "CA" {
			rn := strings.TrimSpace(line[17:20])
			ri, _ := strconv.Atoi(strings.TrimSpace(line[22:26]))
			x, _ := strconv.ParseFloat(strings.TrimSpace(line[30:38]), 64)
			y, _ := strconv.ParseFloat(strings.TrimSpace(line[38:46]), 64)
			z, _ := strconv.ParseFloat(strings.TrimSpace(line[46:54]), 64)
			atoms = append(atoms, CA{ResSeq: ri, X: x, Y: y, Z: z})
			names = append(names, rn)
		}
	}
	rep := AnalyzeDruggability(atoms, names, [3]float64{0.426, 2.414, 0.710}, 11.5)
	if rep.TotalResidues != 361 || rep.PocketResidues < 20 || rep.DruggabilityScore <= 40 {
		t.Fatalf("unexpected real ZmRA3 druggability report: %+v", rep)
	}
	t.Logf("Verified real AF-Q1W5S8 druggability: res=%d helix=%.1f%% strand=%.1f%% coil=%.1f%% pocketRes=%d vol=%.1f Å³ score=%.1f (%s)",
		rep.TotalResidues, rep.HelixPct, rep.StrandPct, rep.CoilPct, rep.PocketResidues, rep.EstVolumeAng3, rep.DruggabilityScore, rep.Grade)
}
