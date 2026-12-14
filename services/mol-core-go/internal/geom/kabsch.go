package geom

import (
	"fmt"
	"math"
	"ra3-molstudio/services/mol-core-go/internal/parser"
)

// Vec3 三维坐标向量
type Vec3 [3]float64

// AlignmentResult Kabsch 刚体叠合结果
type AlignmentResult struct {
	Pairs       int           `json:"pairs"`
	RMSD        float64       `json:"rmsd"`
	Rotation    [3][3]float64 `json:"rotation"`
	Translation Vec3          `json:"translation"`
}

// HBondResult 口袋氢键检测结果
type HBondResult struct {
	ProteinRes  string  `json:"proteinRes"`
	ProteinAtom string  `json:"proteinAtom"`
	LigandRes   string  `json:"ligandRes"`
	LigandAtom  string  `json:"ligandAtom"`
	DistanceAng float64 `json:"distanceAng"`
}

// KabschRMSD 使用四元数特征值法（Horn/Kabsch 等价）精确计算两组三维点集的最小刚体叠合 RMSD
func KabschRMSD(mobile, target []Vec3) (*AlignmentResult, error) {
	n := len(mobile)
	if n == 0 || n != len(target) {
		return nil, fmt.Errorf("point sets must be non-empty and equal length (got %d vs %d)", len(mobile), len(target))
	}
	var cM, cT Vec3
	for i := 0; i < n; i++ {
		for k := 0; k < 3; k++ {
			cM[k] += mobile[i][k]
			cT[k] += target[i][k]
		}
	}
	invN := 1.0 / float64(n)
	for k := 0; k < 3; k++ {
		cM[k] *= invN
		cT[k] *= invN
	}

	// 计算 3x3 交叉协方差矩阵 S = sum (p_i * q_i^T)
	var s [3][3]float64
	for i := 0; i < n; i++ {
		px, py, pz := mobile[i][0]-cM[0], mobile[i][1]-cM[1], mobile[i][2]-cM[2]
		qx, qy, qz := target[i][0]-cT[0], target[i][1]-cT[1], target[i][2]-cT[2]
		s[0][0] += px * qx
		s[0][1] += px * qy
		s[0][2] += px * qz
		s[1][0] += py * qx
		s[1][1] += py * qy
		s[1][2] += py * qz
		s[2][0] += pz * qx
		s[2][1] += pz * qy
		s[2][2] += pz * qz
	}

	// 构造 4x4 对称 Davenport/Horn 矩阵 N
	nMat := [4][4]float64{
		{s[0][0] + s[1][1] + s[2][2], s[1][2] - s[2][1], s[2][0] - s[0][2], s[0][1] - s[1][0]},
		{s[1][2] - s[2][1], s[0][0] - s[1][1] - s[2][2], s[0][1] + s[1][0], s[2][0] + s[0][2]},
		{s[2][0] - s[0][2], s[0][1] + s[1][0], -s[0][0] + s[1][1] - s[2][2], s[1][2] + s[2][1]},
		{s[0][1] - s[1][0], s[2][0] + s[0][2], s[1][2] + s[2][1], -s[0][0] - s[1][1] + s[2][2]},
	}

	q := maxEigenvector4x4(nMat)
	R := quatToMatrix(q)

	// 计算叠合后的平方误差
	var sumSq float64
	for i := 0; i < n; i++ {
		px, py, pz := mobile[i][0]-cM[0], mobile[i][1]-cM[1], mobile[i][2]-cM[2]
		rx := R[0][0]*px + R[0][1]*py + R[0][2]*pz
		ry := R[1][0]*px + R[1][1]*py + R[1][2]*pz
		rz := R[2][0]*px + R[2][1]*py + R[2][2]*pz
		dx := rx - (target[i][0] - cT[0])
		dy := ry - (target[i][1] - cT[1])
		dz := rz - (target[i][2] - cT[2])
		sumSq += dx*dx + dy*dy + dz*dz
	}
	rmsd := math.Sqrt(sumSq * invN)

	// 平移向量 t = cT - R*cM
	trans := Vec3{
		cT[0] - (R[0][0]*cM[0] + R[0][1]*cM[1] + R[0][2]*cM[2]),
		cT[1] - (R[1][0]*cM[0] + R[1][1]*cM[1] + R[1][2]*cM[2]),
		cT[2] - (R[2][0]*cM[0] + R[2][1]*cM[1] + R[2][2]*cM[2]),
	}
	return &AlignmentResult{
		Pairs:       n,
		RMSD:        math.Round(rmsd*10000) / 10000,
		Rotation:    R,
		Translation: trans,
	}, nil
}

// maxEigenvector4x4 用 Jacobi 迭代求解 4x4 对称矩阵最大特征值对应的单位特征向量
func maxEigenvector4x4(a [4][4]float64) [4]float64 {
	v := [4][4]float64{
		{1, 0, 0, 0},
		{0, 1, 0, 0},
		{0, 0, 1, 0},
		{0, 0, 0, 1},
	}
	for iter := 0; iter < 50; iter++ {
		p, q := 0, 1
		maxOff := math.Abs(a[0][1])
		for i := 0; i < 4; i++ {
			for j := i + 1; j < 4; j++ {
				if math.Abs(a[i][j]) > maxOff {
					maxOff = math.Abs(a[i][j])
					p, q = i, j
				}
			}
		}
		if maxOff < 1e-12 {
			break
		}
		theta := 0.5 * math.Atan2(2*a[p][q], a[q][q]-a[p][p])
		c, s := math.Cos(theta), math.Sin(theta)
		app, aqq, apq := a[p][p], a[q][q], a[p][q]
		a[p][p] = c*c*app - 2*s*c*apq + s*s*aqq
		a[q][q] = s*s*app + 2*s*c*apq + c*c*aqq
		a[p][q], a[q][p] = 0, 0
		for k := 0; k < 4; k++ {
			if k != p && k != q {
				akp, akq := a[k][p], a[k][q]
				a[k][p] = c*akp - s*akq
				a[p][k] = a[k][p]
				a[k][q] = s*akp + c*akq
				a[q][k] = a[k][q]
			}
		}
		for k := 0; k < 4; k++ {
			vkp, vkq := v[k][p], v[k][q]
			v[k][p] = c*vkp - s*vkq
			v[k][q] = s*vkp + c*vkq
		}
	}
	bestIdx := 0
	bestVal := a[0][0]
	for i := 1; i < 4; i++ {
		if a[i][i] > bestVal {
			bestVal = a[i][i]
			bestIdx = i
		}
	}
	return [4]float64{v[0][bestIdx], v[1][bestIdx], v[2][bestIdx], v[3][bestIdx]}
}

func quatToMatrix(q [4]float64) [3][3]float64 {
	w, x, y, z := q[0], q[1], q[2], q[3]
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}

// DetectPocketHBonds 检测蛋白与配体之间的极性氢键接触（N/O 距离 <= cutoff）
func DetectPocketHBonds(atoms []parser.Atom, cutoffAng float64) []HBondResult {
	if cutoffAng <= 0 {
		cutoffAng = 3.5
	}
	var protPolar, ligPolar []parser.Atom
	for _, a := range atoms {
		if a.Element != "N" && a.Element != "O" {
			continue
		}
		if a.IsHetAtm && a.ResName != "HOH" {
			ligPolar = append(ligPolar, a)
		} else if !a.IsHetAtm {
			protPolar = append(protPolar, a)
		}
	}
	cutSq := cutoffAng * cutoffAng
	var out []HBondResult
	for _, p := range protPolar {
		for _, l := range ligPolar {
			dx, dy, dz := p.X-l.X, p.Y-l.Y, p.Z-l.Z
			dSq := dx*dx + dy*dy + dz*dz
			if dSq <= cutSq {
				out = append(out, HBondResult{
					ProteinRes:  fmt.Sprintf("%s%d", p.ResName, p.ResSeq),
					ProteinAtom: p.Name,
					LigandRes:   fmt.Sprintf("%s%d", l.ResName, l.ResSeq),
					LigandAtom:  l.Name,
					DistanceAng: math.Round(math.Sqrt(dSq)*100) / 100,
				})
			}
		}
	}
	return out
}
