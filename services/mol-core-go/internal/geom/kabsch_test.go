package geom

import (
	"math"
	"ra3-molstudio/services/mol-core-go/internal/parser"
	"testing"
)

func TestKabschRMSDRigidTransform(t *testing.T) {
	target := []Vec3{{0, 0, 0}, {3.8, 0, 0}, {3.8, 3.8, 0}, {0, 3.8, 2.5}, {1.5, -2.0, 4.1}}
	// 对 target 施加 90° Z 轴旋转 + 平移 (10, -5, 2)
	mobile := make([]Vec3, len(target))
	for i, p := range target {
		mobile[i] = Vec3{-p[1] + 10.0, p[0] - 5.0, p[2] + 2.0}
	}
	res, err := KabschRMSD(mobile, target)
	if err != nil {
		t.Fatalf("KabschRMSD error: %v", err)
	}
	if res.RMSD > 1e-4 {
		t.Fatalf("expected ~0 RMSD for exact rigid motion, got %.6f", res.RMSD)
	}
	// 施加微小扰动验证非零 RMSD
	mobile[0][2] += 1.0
	res2, err := KabschRMSD(mobile, target)
	if err != nil || math.IsNaN(res2.RMSD) || res2.RMSD <= 0.1 {
		t.Fatalf("expected positive RMSD after perturbation, got %+v err=%v", res2, err)
	}
}

func TestDetectPocketHBonds(t *testing.T) {
	atoms := []parser.Atom{
		{Name: "OD1", ResName: "ASP", ResSeq: 108, X: 0, Y: 0, Z: 0, Element: "O", IsHetAtm: false},
		{Name: "O1P", ResName: "T6P", ResSeq: 501, X: 2.75, Y: 0, Z: 0, Element: "O", IsHetAtm: true},
		{Name: "O9", ResName: "T6P", ResSeq: 501, X: 8.5, Y: 0, Z: 0, Element: "O", IsHetAtm: true},
	}
	hb := DetectPocketHBonds(atoms, 3.5)
	if len(hb) != 1 || hb[0].DistanceAng != 2.75 {
		t.Fatalf("expected 1 H-bond at 2.75A, got %+v", hb)
	}
}
