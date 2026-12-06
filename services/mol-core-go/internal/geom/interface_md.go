package geom

import "math"

type ChainAtom struct {
	Chain   string  `json:"chain"`
	ResSeq  int     `json:"resSeq"`
	ResName string  `json:"resName"`
	X, Y, Z float64
}

type InterfaceContact struct {
	ChainA      string  `json:"chainA"`
	ResA        int     `json:"resA"`
	ChainB      string  `json:"chainB"`
	ResB        int     `json:"resB"`
	DistanceAng float64 `json:"distanceAng"`
	SaltBridge  bool    `json:"saltBridge"`
}

func isPos(res string) bool { return res == "LYS" || res == "ARG" || res == "K" || res == "R" }
func isNeg(res string) bool { return res == "ASP" || res == "GLU" || res == "D" || res == "E" }

// DetectChainInterface finds inter-chain contacts (<= cutoffAng) and electrostatic salt bridges.
func DetectChainInterface(atoms []ChainAtom, cutoffAng float64) []InterfaceContact {
	if cutoffAng <= 0 {
		cutoffAng = 8.0
	}
	c2 := cutoffAng * cutoffAng
	var out []InterfaceContact
	for i := 0; i < len(atoms); i++ {
		for j := i + 1; j < len(atoms); j++ {
			if atoms[i].Chain == atoms[j].Chain {
				continue
			}
			dx, dy, dz := atoms[i].X-atoms[j].X, atoms[i].Y-atoms[j].Y, atoms[i].Z-atoms[j].Z
			d2 := dx*dx + dy*dy + dz*dz
			if d2 <= c2 {
				d := math.Round(math.Sqrt(d2)*100) / 100
				sb := d <= 6.5 && ((isPos(atoms[i].ResName) && isNeg(atoms[j].ResName)) || (isNeg(atoms[i].ResName) && isPos(atoms[j].ResName)))
				out = append(out, InterfaceContact{
					ChainA: atoms[i].Chain, ResA: atoms[i].ResSeq,
					ChainB: atoms[j].Chain, ResB: atoms[j].ResSeq,
					DistanceAng: d, SaltBridge: sb,
				})
			}
		}
	}
	return out
}

// ComputeTrajectoryStats computes frame-by-frame RMSD (vs frame 0) and per-residue RMSF across an MD trajectory.
func ComputeTrajectoryStats(frames [][]Vec3) (rmsd []float64, rmsf []float64) {
	nFrames := len(frames)
	if nFrames == 0 || len(frames[0]) == 0 {
		return nil, nil
	}
	nRes := len(frames[0])
	rmsd = make([]float64, nFrames)
	mean := make([]Vec3, nRes)
	for f := 0; f < nFrames; f++ {
		sumSq := 0.0
		for i := 0; i < nRes; i++ {
			dx := frames[f][i][0] - frames[0][i][0]
			dy := frames[f][i][1] - frames[0][i][1]
			dz := frames[f][i][2] - frames[0][i][2]
			sumSq += dx*dx + dy*dy + dz*dz
			mean[i][0] += frames[f][i][0] / float64(nFrames)
			mean[i][1] += frames[f][i][1] / float64(nFrames)
			mean[i][2] += frames[f][i][2] / float64(nFrames)
		}
		rmsd[f] = math.Round(math.Sqrt(sumSq/float64(nRes))*100) / 100
	}
	rmsf = make([]float64, nRes)
	for i := 0; i < nRes; i++ {
		sumSq := 0.0
		for f := 0; f < nFrames; f++ {
			dx := frames[f][i][0] - mean[i][0]
			dy := frames[f][i][1] - mean[i][1]
			dz := frames[f][i][2] - mean[i][2]
			sumSq += dx*dx + dy*dy + dz*dz
		}
		rmsf[i] = math.Round(math.Sqrt(sumSq/float64(nFrames))*100) / 100
	}
	return rmsd, rmsf
}
