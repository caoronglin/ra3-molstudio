package geom

import (
	"errors"
	"math"
)

type SuperposeMetrics struct {
	AlignedPairs int       `json:"alignedPairs"`
	RMSDAng      float64   `json:"rmsdAng"`
	TMScore      float64   `json:"tmScore"`
	GDTTS        float64   `json:"gdtTs"`
	PerResDist   []float64 `json:"perResDist"`
}

// ComputeSuperposeMetrics aligns mobile onto target via Kabsch SVD and computes RMSD, TM-score (Zhang & Skolnick 2004), and GDT-TS.
func ComputeSuperposeMetrics(mobile, target []Vec3) (SuperposeMetrics, error) {
	n := len(mobile)
	if len(target) < n {
		n = len(target)
	}
	if n < 3 {
		return SuperposeMetrics{}, errors.New("at least 3 C-alpha pairs required for structural superposition")
	}
	mob := mobile[:n]
	tgt := target[:n]
	res, err := KabschRMSD(mob, tgt)
	if err != nil {
		return SuperposeMetrics{}, err
	}

	// Apply optimal rotation & translation to compute per-residue distances, TM-score, and GDT-TS
	d0 := 1.24*math.Cbrt(math.Max(16.0, float64(n))-15.0) - 1.8
	if d0 < 0.5 {
		d0 = 0.5
	}
	tmSum := 0.0
	c1, c2, c4, c8 := 0, 0, 0, 0
	perRes := make([]float64, n)

	// Recompute centroids so we transform mob -> tgt
	var cm, ct Vec3
	for i := 0; i < n; i++ {
		for k := 0; k < 3; k++ {
			cm[k] += mob[i][k] / float64(n)
			ct[k] += tgt[i][k] / float64(n)
		}
	}
	R := res.Rotation
	for i := 0; i < n; i++ {
		px, py, pz := mob[i][0]-cm[0], mob[i][1]-cm[1], mob[i][2]-cm[2]
		rx := R[0][0]*px + R[0][1]*py + R[0][2]*pz + ct[0]
		ry := R[1][0]*px + R[1][1]*py + R[1][2]*pz + ct[1]
		rz := R[2][0]*px + R[2][1]*py + R[2][2]*pz + ct[2]
		dx, dy, dz := rx-tgt[i][0], ry-tgt[i][1], rz-tgt[i][2]
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		perRes[i] = math.Round(d*100) / 100
		tmSum += 1.0 / (1.0 + (d/d0)*(d/d0))
		if d <= 1.0 {
			c1++
		}
		if d <= 2.0 {
			c2++
		}
		if d <= 4.0 {
			c4++
		}
		if d <= 8.0 {
			c8++
		}
	}

	tm := math.Round((tmSum/float64(n))*1000) / 1000
	gdt := math.Round((float64(c1+c2+c4+c8)/(4.0*float64(n)))*1000) / 1000
	return SuperposeMetrics{
		AlignedPairs: n,
		RMSDAng:      math.Round(res.RMSD*100) / 100,
		TMScore:      tm,
		GDTTS:        gdt,
		PerResDist:   perRes,
	}, nil
}
