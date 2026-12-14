package geom

import (
	"math"
	"os"
	"strings"
	"testing"

	"ra3-molstudio/services/mol-core-go/internal/parser"
)

func TestSuperposeLDDTInvarianceAndRealHomolog(t *testing.T) {
	zmBytes, err := os.ReadFile("../apiserver/data/AF-Q1W5S8.pdb")
	if err != nil {
		t.Fatal(err)
	}
	dxlBytes, err := os.ReadFile("../../testdata/5DXL.pdb")
	if err != nil {
		t.Fatal(err)
	}
	zmParsed, err := parser.ParsePDB("AF-Q1W5S8.pdb", strings.NewReader(string(zmBytes)))
	if err != nil {
		t.Fatal(err)
	}
	dxlParsed, err := parser.ParsePDB("5DXL.pdb", strings.NewReader(string(dxlBytes)))
	if err != nil {
		t.Fatal(err)
	}
	zm := ExtractCAResidues(zmParsed.Atoms)
	dxl := ExtractCAResidues(dxlParsed.Atoms)

	// 1. Identity & rigid-body SO(3) + translation invariance => LDDT must be 1.0000
	rotated := make([]ResidueCA, len(zm))
	for i, r := range zm {
		rotated[i] = ResidueCA{
			ChainID: r.ChainID,
			ResSeq:  r.ResSeq,
			AA:      r.AA,
			Coord: Vec3{
				-r.Coord[1] + 42.5,
				r.Coord[0] - 18.2,
				r.Coord[2] + 9.7,
			},
		}
	}
	idRes, err := SuperposeResidues(rotated, zm)
	if err != nil {
		t.Fatal(err)
	}
	if idRes.LDDT != 1.0 || len(idRes.PerResLDDT) != idRes.AlignedPairs {
		t.Fatalf("expected LDDT=1.0000 on rigid transform, got %.4f (perRes=%d)", idRes.LDDT, len(idRes.PerResLDDT))
	}

	// 2. Real distant homolog ZmRA3 <-> 5DXL should yield non-trivial local fidelity
	homRes, err := SuperposeResidues(zm, dxl)
	if err != nil {
		t.Fatal(err)
	}
	if homRes.LDDT <= 0.35 || homRes.LDDT >= 0.95 {
		t.Fatalf("unexpected ZmRA3<->5DXL LDDT=%.4f", homRes.LDDT)
	}
	t.Logf("PASS ZmRA3<->5DXL Cα-LDDT=%.4f (aligned=%d, RMSD=%.2f Å)", homRes.LDDT, homRes.AlignedPairs, homRes.RMSDAng)

	// 3. Edge case: empty pairs
	emptyLddt, emptyPer := computeLDDT(zm, dxl, nil)
	if emptyLddt != 0 || emptyPer != nil {
		t.Fatalf("expected 0, nil for empty pairs")
	}

	// 4. Isolated distant pairs (>15 Å apart) yield 0 valid neighbors
	far := []ResidueCA{
		{ResSeq: 1, Coord: Vec3{0, 0, 0}},
		{ResSeq: 2, Coord: Vec3{30, 0, 0}},
	}
	farLddt, farPer := computeLDDT(far, far, []indexPair{{0, 0}, {1, 1}})
	if farLddt != 0 || len(farPer) != 2 {
		t.Fatalf("expected 0 for >15A isolated pairs, got %.4f", farLddt)
	}

	// 5. Monotonicity: adding 2.5 Å coordinate perturbation strictly lowers LDDT
	noisy := make([]ResidueCA, len(zm))
	for i, r := range zm {
		dx := 2.5 * math.Sin(float64(i)*1.3)
		dy := 2.5 * math.Cos(float64(i)*1.7)
		noisy[i] = ResidueCA{
			ChainID: r.ChainID,
			ResSeq:  r.ResSeq,
			AA:      r.AA,
			Coord:   Vec3{r.Coord[0] + dx, r.Coord[1] + dy, r.Coord[2]},
		}
	}
	noisyRes, err := SuperposeResidues(noisy, zm)
	if err != nil {
		t.Fatal(err)
	}
	if noisyRes.LDDT >= 0.85 || noisyRes.LDDT <= 0.1 {
		t.Fatalf("expected noisy LDDT in (0.1, 0.85), got %.4f", noisyRes.LDDT)
	}
	t.Logf("PASS noisy perturbation LDDT=%.4f < 1.0000", noisyRes.LDDT)
}
