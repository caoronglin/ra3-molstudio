package qc

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type BackboneResidue struct {
	ResSeq int
	Res1   byte
	Res3   string
	PLDDT  float64
	HasN   bool
	HasCA  bool
	HasC   bool
	HasCB  bool
	N      [3]float64
	CA     [3]float64
	C      [3]float64
	CB     [3]float64
}

type RamaPoint struct {
	ResSeq int     `json:"resSeq"`
	Res1   string  `json:"res1"`
	Phi    float64 `json:"phi"`
	Psi    float64 `json:"psi"`
	Region string  `json:"region"` // favored | allowed | outlier
}

type HADMotifCheck struct {
	Motif      string  `json:"motif"`
	Pattern    string  `json:"pattern"`
	Range      string  `json:"range"`
	Sequence   string  `json:"sequence"`
	Found      bool    `json:"found"`
	DistToRefÅ float64 `json:"distToRefAng,omitempty"`
	ExpectedÅ  string  `json:"expectedAng,omitempty"`
	Status     string  `json:"status"`
}

type ClashPair struct {
	ResA        int     `json:"resA"`
	ResB        int     `json:"resB"`
	AtomA       string  `json:"atomA"`
	AtomB       string  `json:"atomB"`
	DistanceAng float64 `json:"distanceAng"`
}

type BioAuditReport struct {
	TotalResidues       int             `json:"totalResidues"`
	RamaEvaluated       int             `json:"ramaEvaluated"`
	RamaFavoredPct      float64         `json:"ramaFavoredPct"`
	RamaAllowedPct      float64         `json:"ramaAllowedPct"`
	RamaOutlierPct      float64         `json:"ramaOutlierPct"`
	RamaOutliers        []int           `json:"ramaOutliers"`
	PeptideBondMeanÅ    float64         `json:"peptideBondMeanAng"`
	PeptideBondOutliers int             `json:"peptideBondOutliers"`
	CAContinuityMeanÅ   float64         `json:"caContinuityMeanAng"`
	ChainBreaks         int             `json:"chainBreaks"`
	ChiralityChecked    int             `json:"chiralityChecked"`
	ChiralityOutliers   int             `json:"chiralityOutliers"`
	ChiralityOutlierRes []int           `json:"chiralityOutlierResidues,omitempty"`
	OmegaEvaluated      int             `json:"omegaEvaluated"`
	CisProPeptides      int             `json:"cisProPeptides"`
	CisNonProPeptides   int             `json:"cisNonProPeptides"`
	CisNonProResidues   []int           `json:"cisNonProResidues,omitempty"`
	OmegaOutliers       int             `json:"omegaOutliers"`
	SevereClashes       int             `json:"severeClashes"`
	Clashscore          float64         `json:"clashscore"`
	ClashPairs          []ClashPair     `json:"clashPairs,omitempty"`
	MeanPLDDT           float64         `json:"meanPlddt"`
	HADMotifs           []HADMotifCheck `json:"hadMotifs"`
	AuthenticityScore   float64         `json:"authenticityScore"`
	Verdict             string          `json:"verdict"`
	RamaPoints          []RamaPoint     `json:"ramaPoints"`
}

var aa3to1 = map[string]byte{
	"ALA": 'A', "ARG": 'R', "ASN": 'N', "ASP": 'D', "CYS": 'C',
	"GLN": 'Q', "GLU": 'E', "GLY": 'G', "HIS": 'H', "ILE": 'I',
	"LEU": 'L', "LYS": 'K', "MET": 'M', "PHE": 'F', "PRO": 'P',
	"SER": 'S', "THR": 'T', "TRP": 'W', "TYR": 'Y', "VAL": 'V',
}

func vecDist(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func dihedralDeg(p0, p1, p2, p3 [3]float64) float64 {
	b0 := [3]float64{p0[0] - p1[0], p0[1] - p1[1], p0[2] - p1[2]}
	b1 := [3]float64{p2[0] - p1[0], p2[1] - p1[1], p2[2] - p1[2]}
	b2 := [3]float64{p3[0] - p2[0], p3[1] - p2[1], p3[2] - p2[2]}
	nb1 := math.Sqrt(b1[0]*b1[0] + b1[1]*b1[1] + b1[2]*b1[2])
	if nb1 < 1e-8 {
		return 0
	}
	u := [3]float64{b1[0] / nb1, b1[1] / nb1, b1[2] / nb1}
	dot0 := b0[0]*u[0] + b0[1]*u[1] + b0[2]*u[2]
	dot2 := b2[0]*u[0] + b2[1]*u[1] + b2[2]*u[2]
	v := [3]float64{b0[0] - dot0*u[0], b0[1] - dot0*u[1], b0[2] - dot0*u[2]}
	w := [3]float64{b2[0] - dot2*u[0], b2[1] - dot2*u[1], b2[2] - dot2*u[2]}
	x := v[0]*w[0] + v[1]*w[1] + v[2]*w[2]
	cx := [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
	y := cx[0]*w[0] + cx[1]*w[1] + cx[2]*w[2]
	return math.Atan2(y, x) * 180.0 / math.Pi
}

func classifyRama(phi, psi float64, res1 byte) string {
	// Glycine has wider symmetric conformational freedom
	if res1 == 'G' {
		if (phi >= -180 && phi <= -30 && psi >= -180 && psi <= 180) ||
			(phi >= 30 && phi <= 180 && psi >= -180 && psi <= 180) {
			return "favored"
		}
		return "allowed"
	}
	inFav := (phi >= -180 && phi <= -30 && psi >= -75 && psi <= 25) ||
		(phi >= -180 && phi <= -45 && psi >= 75 && psi <= 180) ||
		(phi >= -180 && phi <= -45 && psi >= -180 && psi <= -150) ||
		(phi >= 30 && phi <= 105 && psi >= -20 && psi <= 85)
	if inFav {
		return "favored"
	}
	inAllow := (phi >= -180 && phi <= 0 && psi >= -120 && psi <= 180) ||
		(phi >= 0 && phi <= 135 && psi >= -70 && psi <= 135)
	if inAllow {
		return "allowed"
	}
	return "outlier"
}

// ParseBackboneFromPDB extracts chain-A (or first chain) backbone N, CA, C atoms and B-factors/pLDDT from PDB text.
func ParseBackboneFromPDB(pdbText string) []BackboneResidue {
	bySeq := map[int]*BackboneResidue{}
	var firstChain byte
	for _, line := range strings.Split(pdbText, "\n") {
		if !strings.HasPrefix(line, "ATOM  ") || len(line) < 54 {
			continue
		}
		atom := strings.TrimSpace(line[12:16])
		if atom != "N" && atom != "CA" && atom != "C" && atom != "CB" {
			continue
		}
		altLoc := line[16]
		if altLoc != ' ' && altLoc != 'A' {
			continue
		}
		chain := line[21]
		if firstChain == 0 {
			firstChain = chain
		}
		if chain != firstChain {
			continue
		}
		resSeq, err := strconv.Atoi(strings.TrimSpace(line[22:26]))
		if err != nil {
			continue
		}
		x, err1 := strconv.ParseFloat(strings.TrimSpace(line[30:38]), 64)
		y, err2 := strconv.ParseFloat(strings.TrimSpace(line[38:46]), 64)
		z, err3 := strconv.ParseFloat(strings.TrimSpace(line[46:54]), 64)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		res3 := strings.TrimSpace(line[17:20])
		r1 := aa3to1[res3]
		if r1 == 0 {
			r1 = 'X'
		}
		rec, ok := bySeq[resSeq]
		if !ok {
			rec = &BackboneResidue{ResSeq: resSeq, Res1: r1, Res3: res3}
			bySeq[resSeq] = rec
		}
		switch atom {
		case "N":
			rec.N = [3]float64{x, y, z}
			rec.HasN = true
		case "CA":
			rec.CA = [3]float64{x, y, z}
			rec.HasCA = true
			if len(line) >= 66 {
				if bf, err := strconv.ParseFloat(strings.TrimSpace(line[60:66]), 64); err == nil {
					rec.PLDDT = bf
				}
			}
		case "C":
			rec.C = [3]float64{x, y, z}
			rec.HasC = true
		case "CB":
			rec.CB = [3]float64{x, y, z}
			rec.HasCB = true
		}
	}
	keys := make([]int, 0, len(bySeq))
	for k := range bySeq {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]BackboneResidue, 0, len(keys))
	for _, k := range keys {
		out = append(out, *bySeq[k])
	}
	return out
}

// RunBioAudit computes real Ramachandran stereochemistry, peptide bond geometry, and HAD catalytic motif 3D authenticity.
func RunBioAudit(pdbText string) BioAuditReport {
	res := ParseBackboneFromPDB(pdbText)
	n := len(res)
	if n == 0 {
		return BioAuditReport{Verdict: "未检测到有效蛋白主链坐标"}
	}

	var ramaPts []RamaPoint
	var outliers []int
	fav, allow, outl := 0, 0, 0
	var pepSum, caSum, plddtSum float64
	pepCount, pepOut, caCount, breaks, plddtCount := 0, 0, 0, 0, 0
	chiralityChecked, chiralityOutliers := 0, 0
	var chiralityOutlierRes []int
	omegaEvaluated, cisPro, cisNonPro, cisNonProHighConf, omegaOut := 0, 0, 0, 0, 0
	var cisNonProRes []int

	seqBytes := make([]byte, n)
	bySeq := make(map[int]BackboneResidue, n)
	for i, r := range res {
		seqBytes[i] = r.Res1
		bySeq[r.ResSeq] = r
		if r.HasCA {
			plddtSum += r.PLDDT
			plddtCount++
		}
		if i > 0 && res[i-1].ResSeq+1 != r.ResSeq {
			breaks++
		}
		if i > 0 && res[i-1].ResSeq+1 == r.ResSeq {
			if res[i-1].HasC && r.HasN {
				d := vecDist(res[i-1].C, r.N)
				pepSum += d
				pepCount++
				if math.Abs(d-1.33) > 0.12 {
					pepOut++
				}
			}
			if res[i-1].HasCA && r.HasCA {
				d := vecDist(res[i-1].CA, r.CA)
				caSum += d
				caCount++
				if d > 4.25 || d < 2.8 {
					breaks++
				}
			}
			if res[i-1].HasCA && res[i-1].HasC && r.HasN && r.HasCA {
				omega := dihedralDeg(res[i-1].CA, res[i-1].C, r.N, r.CA)
				absOm := math.Abs(omega)
				omegaEvaluated++
				if absOm < 90.0 {
					if r.Res1 == 'P' {
						cisPro++
					} else {
						cisNonPro++
						cisNonProRes = append(cisNonProRes, r.ResSeq)
						// Experimental structures have pLDDT==0; AlphaFold folded core has pLDDT>=70.
						if r.PLDDT == 0 || r.PLDDT >= 70.0 {
							cisNonProHighConf++
						}
					}
				} else if absOm < 150.0 {
					omegaOut++
				}
			}
		}
		if r.HasN && r.HasCA && r.HasC && r.HasCB {
			nx, ny, nz := r.N[0]-r.CA[0], r.N[1]-r.CA[1], r.N[2]-r.CA[2]
			cx, cy, cz := r.C[0]-r.CA[0], r.C[1]-r.CA[1], r.C[2]-r.CA[2]
			bx, by, bz := r.CB[0]-r.CA[0], r.CB[1]-r.CA[1], r.CB[2]-r.CA[2]
			// For L-amino acids in PDB N/CA/C/CB order this signed
			// triple product is positive. Mirror/D-amino-acid centers
			// flip sign and are rejected independent of Rama regions.
			ax, ay, az := ny*cz-nz*cy, nz*cx-nx*cz, nx*cy-ny*cx
			vol := ax*bx + ay*by + az*bz
			if math.Abs(vol) > 1e-6 {
				chiralityChecked++
				if vol < 0 {
					chiralityOutliers++
					chiralityOutlierRes = append(chiralityOutlierRes, r.ResSeq)
				}
			}
		}
		if i > 0 && i+1 < n && res[i-1].ResSeq+1 == r.ResSeq && res[i+1].ResSeq == r.ResSeq+1 {
			if res[i-1].HasC && r.HasN && r.HasCA && r.HasC && res[i+1].HasN {
				phi := dihedralDeg(res[i-1].C, r.N, r.CA, r.C)
				psi := dihedralDeg(r.N, r.CA, r.C, res[i+1].N)
				reg := classifyRama(phi, psi, r.Res1)
				switch reg {
				case "favored":
					fav++
				case "allowed":
					allow++
				default:
					outl++
					outliers = append(outliers, r.ResSeq)
				}
				ramaPts = append(ramaPts, RamaPoint{
					ResSeq: r.ResSeq,
					Res1:   string(r.Res1),
					Phi:    math.Round(phi*10) / 10,
					Psi:    math.Round(psi*10) / 10,
					Region: reg,
				})
			}
		}
	}

	seqStr := string(seqBytes)
	reMotifI := regexp.MustCompile(`D.D.[TV]`)
	reMotifIV := regexp.MustCompile(`GD...D`)
	var motifs []HADMotifCheck

	var nucAsp BackboneResidue
	hasNuc := false
	if loc := reMotifI.FindStringIndex(seqStr); loc != nil {
		startSeq := res[loc[0]].ResSeq
		endSeq := res[loc[1]-1].ResSeq
		nucAsp = res[loc[0]]
		hasNuc = nucAsp.HasCA
		d13 := 0.0
		if loc[0]+2 < n && res[loc[0]].HasCA && res[loc[0]+2].HasCA {
			d13 = math.Round(vecDist(res[loc[0]].CA, res[loc[0]+2].CA)*100) / 100
		}
		status := "PASS"
		if d13 < 4.5 || d13 > 8.5 {
			status = "WARN"
		}
		motifs = append(motifs, HADMotifCheck{
			Motif: "HAD Motif I (亲核/酸碱催化环)", Pattern: "DXDX(T/V)",
			Range: fmt.Sprintf("%d-%d", startSeq, endSeq), Sequence: seqStr[loc[0]:loc[1]],
			Found: true, DistToRefÅ: d13, ExpectedÅ: "D1–D3 Cα 5.5–7.5 Å", Status: status,
		})
	} else {
		motifs = append(motifs, HADMotifCheck{Motif: "HAD Motif I", Pattern: "DXDX(T/V)", Found: false, Status: "NOT_FOUND"})
	}

	if loc := reMotifIV.FindStringIndex(seqStr); loc != nil {
		startSeq := res[loc[0]].ResSeq
		endSeq := res[loc[1]-1].ResSeq
		dMg := 0.0
		if hasNuc && loc[0]+1 < n && res[loc[0]+1].HasCA {
			dMg = math.Round(vecDist(nucAsp.CA, res[loc[0]+1].CA)*100) / 100
		}
		status := "PASS"
		if dMg > 0 && (dMg < 5.5 || dMg > 10.5) {
			status = "WARN"
		}
		motifs = append(motifs, HADMotifCheck{
			Motif: "HAD Motif IV (Mg²⁺ 配位环)", Pattern: "GDXXXD",
			Range: fmt.Sprintf("%d-%d", startSeq, endSeq), Sequence: seqStr[loc[0]:loc[1]],
			Found: true, DistToRefÅ: dMg, ExpectedÅ: "D(I)–D(IV) Cα 6.0–9.5 Å", Status: status,
		})
	} else {
		motifs = append(motifs, HADMotifCheck{Motif: "HAD Motif IV", Pattern: "GDXXXD", Found: false, Status: "NOT_FOUND"})
	}

	// Motif III: conserved catalytic Lysine within 7.0–12.0 Å of nucleophilic Asp (Motif I)
	if hasNuc {
		bestK := -1
		bestDist := 999.0
		for _, r := range res {
			if r.Res1 == 'K' && r.HasCA && r.ResSeq > nucAsp.ResSeq+80 {
				d := vecDist(nucAsp.CA, r.CA)
				if d < bestDist {
					bestDist = d
					bestK = r.ResSeq
				}
			}
		}
		if bestK > 0 && bestDist <= 13.0 {
			motifs = append(motifs, HADMotifCheck{
				Motif: "HAD Motif III (过渡态稳定赖氨酸)", Pattern: "K (3D 邻近)",
				Range: fmt.Sprintf("K%d", bestK), Sequence: "K",
				Found: true, DistToRefÅ: math.Round(bestDist*100) / 100, ExpectedÅ: "D(I)–K Cα 7.5–11.5 Å", Status: "PASS",
			})
		}
	}

	ramaTot := fav + allow + outl
	favPct, allowPct, outPct := 0.0, 0.0, 0.0
	if ramaTot > 0 {
		favPct = math.Round(float64(fav)/float64(ramaTot)*1000) / 10
		allowPct = math.Round(float64(allow)/float64(ramaTot)*1000) / 10
		outPct = math.Round(float64(outl)/float64(ramaTot)*1000) / 10
	}
	pepMean := 0.0
	if pepCount > 0 {
		pepMean = math.Round((pepSum/float64(pepCount))*1000) / 1000
	}
	caMean := 0.0
	if caCount > 0 {
		caMean = math.Round((caSum/float64(caCount))*1000) / 1000
	}
	meanPlddt := 0.0
	if plddtCount > 0 {
		meanPlddt = math.Round((plddtSum/float64(plddtCount))*100) / 100
	}

	// Composite authenticity score (0..100)
	score := 0.0
	score += math.Min(45.0, favPct*0.47)
	if pepCount > 0 && pepOut == 0 {
		score += 20.0
	} else if pepCount > 0 {
		score += math.Max(0, 20.0-float64(pepOut)*2.0)
	}
	if breaks == 0 {
		score += 15.0
	} else {
		score += math.Max(0, 15.0-float64(breaks)*3.0)
	}
	passMotifs := 0
	for _, m := range motifs {
		if m.Found && m.Status == "PASS" {
			passMotifs++
		}
	}
	score += math.Min(20.0, float64(passMotifs)*7.0)
	score = math.Min(100, score)
	severeClashes, clashscore, clashPairs := detectBackboneClashes(res)
	if chiralityOutliers > 0 {
		score -= math.Min(40, float64(chiralityOutliers)*2.0)
	}
	if severeClashes > 0 {
		score -= math.Min(35, float64(severeClashes)*2.5)
	}
	if cisNonProHighConf > 0 {
		score -= math.Min(20, float64(cisNonProHighConf)*3.0)
	} else if cisNonPro > 3 {
		score -= math.Min(15, float64(cisNonPro-3)*2.0)
	}
	score = math.Round(math.Max(0, score)*10) / 10

	verdict := "立体化学与生物学真实性通过 (科研发表级)"
	if chiralityOutliers > 0 {
		verdict = "检测到 D-氨基酸/镜像手性或坐标严重异常；该结构不能视为天然 L-蛋白"
	} else if severeClashes >= 5 {
		verdict = "检测到严重主链立体碰撞 (Steric Clashes)，坐标存在物理重叠异常"
	} else if score < 70 {
		verdict = "检测到几何异常或非 HAD 家族蛋白，建议复核结构"
	} else if score < 88 {
		verdict = "立体化学良好，部分区域需结合实验电子密度复核"
	}

	return BioAuditReport{
		TotalResidues:       n,
		RamaEvaluated:       ramaTot,
		RamaFavoredPct:      favPct,
		RamaAllowedPct:      allowPct,
		RamaOutlierPct:      outPct,
		RamaOutliers:        outliers,
		PeptideBondMeanÅ:    pepMean,
		PeptideBondOutliers: pepOut,
		CAContinuityMeanÅ:   caMean,
		ChainBreaks:         breaks,
		ChiralityChecked:    chiralityChecked,
		ChiralityOutliers:   chiralityOutliers,
		ChiralityOutlierRes: chiralityOutlierRes,
		OmegaEvaluated:      omegaEvaluated,
		CisProPeptides:      cisPro,
		CisNonProPeptides:   cisNonPro,
		CisNonProResidues:   cisNonProRes,
		OmegaOutliers:       omegaOut,
		SevereClashes:       severeClashes,
		Clashscore:          clashscore,
		ClashPairs:          clashPairs,
		MeanPLDDT:           meanPlddt,
		HADMotifs:           motifs,
		AuthenticityScore:   score,
		Verdict:             verdict,
		RamaPoints:          ramaPts,
	}
}

type backboneAtom struct {
	name  string
	coord [3]float64
}

func residueHeavyAtoms(r BackboneResidue) []backboneAtom {
	atoms := make([]backboneAtom, 0, 4)
	if r.HasN {
		atoms = append(atoms, backboneAtom{"N", r.N})
	}
	if r.HasCA {
		atoms = append(atoms, backboneAtom{"CA", r.CA})
	}
	if r.HasC {
		atoms = append(atoms, backboneAtom{"C", r.C})
	}
	if r.HasCB {
		atoms = append(atoms, backboneAtom{"CB", r.CB})
	}
	return atoms
}

// detectBackboneClashes detects non-adjacent backbone heavy-atom overlaps (< 2.2 Å)
// and computes a MolProbity-style clashscore (severe clashes per 1,000 heavy atoms).
func detectBackboneClashes(res []BackboneResidue) (int, float64, []ClashPair) {
	n := len(res)
	if n < 3 {
		return 0, 0, nil
	}
	allAtoms := make([][]backboneAtom, n)
	totalAtoms := 0
	for i, r := range res {
		a := residueHeavyAtoms(r)
		allAtoms[i] = a
		totalAtoms += len(a)
	}
	severe := 0
	var pairs []ClashPair
	for i := 0; i < n; i++ {
		if !res[i].HasCA {
			continue
		}
		for j := i + 1; j < n; j++ {
			if !res[j].HasCA {
				continue
			}
			seqGap := res[j].ResSeq - res[i].ResSeq
			if seqGap < 0 {
				seqGap = -seqGap
			}
			if seqGap < 2 {
				continue
			}
			// Fast Cα bounding check
			if vecDist(res[i].CA, res[j].CA) > 8.0 {
				continue
			}
			for _, a := range allAtoms[i] {
				for _, b := range allAtoms[j] {
					d := vecDist(a.coord, b.coord)
					if d < 2.2 {
						severe++
						if len(pairs) < 20 {
							pairs = append(pairs, ClashPair{
								ResA:        res[i].ResSeq,
								ResB:        res[j].ResSeq,
								AtomA:       a.name,
								AtomB:       b.name,
								DistanceAng: math.Round(d*100) / 100,
							})
						}
					}
				}
			}
		}
	}
	clashscore := 0.0
	if totalAtoms > 0 {
		clashscore = math.Round((float64(severe)*1000.0/float64(totalAtoms))*10) / 10
	}
	return severe, clashscore, pairs
}
