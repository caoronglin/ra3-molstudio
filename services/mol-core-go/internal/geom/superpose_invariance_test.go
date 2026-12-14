package geom

import (
	"math"
	"math/rand"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ra3-molstudio/services/mol-core-go/internal/parser"
)

func loadCAResidues(t *testing.T, path string) []ResidueCA {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	st, err := parser.ParseAuto("fixture", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	res := ExtractCAResidues(st.Atoms)
	if len(res) < 3 {
		t.Fatalf("%s: only %d CA residues", path, len(res))
	}
	return res
}

func coordsOf(res []ResidueCA) []Vec3 {
	out := make([]Vec3, len(res))
	for i := range res {
		out[i] = res[i].Coord
	}
	return out
}

func TestSuperposeInvariance(t *testing.T) {
	zm := loadCAResidues(t, "../apiserver/data/AF-Q1W5S8.pdb")
	zmCoords := coordsOf(zm)

	identity, err := ComputeSuperposeMetrics(zmCoords, zmCoords)
	if err != nil {
		t.Fatalf("identity superposition: %v", err)
	}
	if identity.RMSDAng > 0.01 {
		t.Fatalf("identity RMSD %.4f > 0.01 Å", identity.RMSDAng)
	}
	if math.Abs(identity.TMScore-1.0) > 0.001 {
		t.Fatalf("identity TM %.6f not within 0.001 of 1", identity.TMScore)
	}
	t.Logf("PASS identity: pairs=%d RMSD=%.4f Å TM=%.6f", identity.AlignedPairs, identity.RMSDAng, identity.TMScore)

	// Remove the first ten residues without supplying sequence or numbering:
	// the ordered-offset search must recover the correct correspondence.
	truncated := zmCoords[10:]
	offset, err := ComputeSuperposeMetrics(truncated, zmCoords)
	if err != nil {
		t.Fatalf("N-terminal truncation: %v", err)
	}
	if offset.RMSDAng > 1.0 {
		t.Fatalf("10-residue N-terminal offset RMSD %.3f > 1.0 Å", offset.RMSDAng)
	}
	if offset.AlignedPairs < 330 {
		t.Fatalf("offset alignedPairs %d < 330", offset.AlignedPairs)
	}
	t.Logf("PASS N-terminal +10 offset: pairs=%d RMSD=%.4f Å TM=%.4f", offset.AlignedPairs, offset.RMSDAng, offset.TMScore)

	// Randomize coordinate array order. Distance fingerprints, not indices,
	// must recover the same rigid transform and TM score.
	shuffled := append([]Vec3(nil), zmCoords...)
	rng := rand.New(rand.NewSource(20261214))
	rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	permuted, err := ComputeSuperposeMetrics(shuffled, zmCoords)
	if err != nil {
		t.Fatalf("shuffled superposition: %v", err)
	}
	if math.Abs(permuted.TMScore-identity.TMScore) > 0.02 {
		t.Fatalf("shuffle TM difference %.4f > 0.02 (identity %.4f shuffled %.4f)", math.Abs(permuted.TMScore-identity.TMScore), identity.TMScore, permuted.TMScore)
	}
	t.Logf("PASS input-order invariance: pairs=%d RMSD=%.4f Å TM=%.4f deltaTM=%.6f", permuted.AlignedPairs, permuted.RMSDAng, permuted.TMScore, math.Abs(permuted.TMScore-identity.TMScore))
}

type usalignFixture struct {
	AlignedLength int
	RMSD          float64
	TMByMobile    float64 // normalized by Structure_1 (ZmRA3)
	TMByTarget    float64 // normalized by Structure_2 (5DXL)
}

func parseUSalignFixture(t *testing.T, raw string) usalignFixture {
	t.Helper()
	var out usalignFixture
	reAli := regexp.MustCompile(`Aligned length=\s*(\d+),\s*RMSD=\s*([0-9.]+)`)
	m := reAli.FindStringSubmatch(raw)
	if m == nil {
		t.Fatalf("US-align fixture missing aligned length/RMSD")
	}
	out.AlignedLength, _ = strconv.Atoi(m[1])
	out.RMSD, _ = strconv.ParseFloat(m[2], 64)
	reTM1 := regexp.MustCompile(`TM-score=\s*([0-9.]+) \(normalized by length of Structure_1`)
	reTM2 := regexp.MustCompile(`TM-score=\s*([0-9.]+) \(normalized by length of Structure_2`)
	m1 := reTM1.FindStringSubmatch(raw)
	m2 := reTM2.FindStringSubmatch(raw)
	if m1 == nil || m2 == nil {
		t.Fatalf("US-align fixture missing TM scores")
	}
	out.TMByMobile, _ = strconv.ParseFloat(m1[1], 64)
	out.TMByTarget, _ = strconv.ParseFloat(m2[1], 64)
	return out
}

func TestSuperposeMatchesUSalignFixture(t *testing.T) {
	zm := loadCAResidues(t, "../apiserver/data/AF-Q1W5S8.pdb")
	x5 := loadCAResidues(t, "../../testdata/5DXL.pdb")
	fixtureRaw, err := os.ReadFile("../../testdata/usalign_zmra3_5dxl.txt")
	if err != nil {
		t.Fatalf("read US-align fixture: %v", err)
	}
	gold := parseUSalignFixture(t, string(fixtureRaw))
	got, err := SuperposeResidues(zm, x5)
	if err != nil {
		t.Fatalf("ZmRA3↔5DXL superposition: %v", err)
	}
	t.Logf("US-align gold: pairs=%d RMSD=%.2f TM_mobile=%.5f TM_target=%.5f", gold.AlignedLength, gold.RMSD, gold.TMByMobile, gold.TMByTarget)
	t.Logf("MolStudio:     pairs=%d RMSD=%.2f TM_mobile=%.4f TM_target=%.4f", got.AlignedPairs, got.RMSDAng, got.TMByMobile, got.TMByTarget)

	tmDiff := math.Max(math.Abs(got.TMByMobile-gold.TMByMobile), math.Abs(got.TMByTarget-gold.TMByTarget))
	if tmDiff > 0.03 {
		t.Fatalf("TM-score difference %.4f > 0.03", tmDiff)
	}
	if math.Abs(got.RMSDAng-gold.RMSD) > 0.5 {
		t.Fatalf("RMSD difference %.2f > 0.5 Å", math.Abs(got.RMSDAng-gold.RMSD))
	}
	relPairs := math.Abs(float64(got.AlignedPairs-gold.AlignedLength)) / float64(gold.AlignedLength)
	if relPairs > 0.05 {
		t.Fatalf("aligned-pair count difference %.1f%% > 5%% (%d vs %d)", relPairs*100, got.AlignedPairs, gold.AlignedLength)
	}
}
