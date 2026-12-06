package geom

import (
	"math"
	"testing"
)

func TestComputeSuperposeMetricsExactAndPerturbed(t *testing.T) {
	// Generate a 40-residue helix-like Cα trace and apply a rigid rotation + translation + small noise
	n := 40
	tgt := make([]Vec3, n)
	mob := make([]Vec3, n)
	theta := 0.75
	ct, st := math.Cos(theta), math.Sin(theta)
	for i := 0; i < n; i++ {
		fi := float64(i)
		x, y, z := 2.3*math.Cos(fi*1.74), 2.3*math.Sin(fi*1.74), 1.5*fi
		tgt[i] = Vec3{x, y, z}
		// Rotate around Z + translate + 0.15 Å perturbation
		mob[i] = Vec3{ct*x - st*y + 12.5, st*x + ct*y - 4.2, z + 3.1 + 0.12*math.Sin(fi)}
	}
	m, err := ComputeSuperposeMetrics(mob, tgt)
	if err != nil {
		t.Fatalf("ComputeSuperposeMetrics failed: %v", err)
	}
	if m.AlignedPairs != n || m.RMSDAng > 0.2 || m.TMScore < 0.95 || m.GDTTS < 0.95 {
		t.Fatalf("unexpected superposition metrics: %+v", m)
	}
	t.Logf("Verified Kabsch Superposition: pairs=%d RMSD=%.2f Å TM=%.3f GDT-TS=%.3f", m.AlignedPairs, m.RMSDAng, m.TMScore, m.GDTTS)
}
