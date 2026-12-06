package geom

import "testing"

func TestInterfaceAndMDStats(t *testing.T) {
	atoms := []ChainAtom{
		{Chain: "A", ResSeq: 148, ResName: "ARG", X: 0, Y: 0, Z: 0},
		{Chain: "B", ResSeq: 305, ResName: "ASP", X: 4.2, Y: 0, Z: 0},
		{Chain: "B", ResSeq: 310, ResName: "ALA", X: 18.0, Y: 0, Z: 0},
	}
	contacts := DetectChainInterface(atoms, 8.0)
	if len(contacts) != 1 || !contacts[0].SaltBridge {
		t.Fatalf("expected 1 salt-bridge interface contact, got %+v", contacts)
	}

	frames := [][]Vec3{
		{{0, 0, 0}, {5, 0, 0}},
		{{0, 0, 0}, {5, 1.0, 0}},
		{{0, 0, 0}, {5, 2.0, 0}},
	}
	rmsd, rmsf := ComputeTrajectoryStats(frames)
	if len(rmsd) != 3 || rmsd[0] != 0 || rmsd[2] <= rmsd[1] {
		t.Fatalf("unexpected rmsd: %+v", rmsd)
	}
	if len(rmsf) != 2 || rmsf[0] != 0 || rmsf[1] <= 0.5 {
		t.Fatalf("unexpected rmsf: %+v", rmsf)
	}
}
