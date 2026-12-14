package qc

import (
	"math"
	"sort"
)

type PocketDruggabilityReport struct {
	TotalResidues       int     `json:"totalResidues"`
	HelixPct            float64 `json:"helixPct"`
	StrandPct           float64 `json:"strandPct"`
	CoilPct             float64 `json:"coilPct"`
	PocketResidues      int     `json:"pocketResidues"`
	EstVolumeAng3       float64 `json:"estVolumeAng3"`
	HydrophobicRatioPct float64 `json:"hydrophobicRatioPct"`
	DruggabilityScore   float64 `json:"druggabilityScore"`
	Grade               string  `json:"grade"`
}

func distCA(a, b CA) float64 {
	dx, dy, dz := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func isHydrophobicRes(res string) bool {
	switch res {
	case "ALA", "VAL", "ILE", "LEU", "MET", "PHE", "TRP", "PRO":
		return true
	}
	return false
}

// AnalyzeDruggability computes Cα-geometry secondary structure composition and pocket druggability around pocketCenter.
func AnalyzeDruggability(atoms []CA, resNames []string, pocketCenter [3]float64, pocketRadius float64) PocketDruggabilityReport {
	n := len(atoms)
	if n == 0 {
		return PocketDruggabilityReport{}
	}
	if pocketRadius <= 0 {
		pocketRadius = 11.5
	}

	helix, strand, coil := 0, 0, 0
	for i := 0; i < n; i++ {
		if i >= 1 && i+3 < n {
			d2 := distCA(atoms[i], atoms[i+2])
			d3 := distCA(atoms[i], atoms[i+3])
			if d2 >= 4.8 && d2 <= 6.0 && d3 >= 4.7 && d3 <= 6.2 {
				helix++
				continue
			}
			if d2 >= 6.0 && d2 <= 7.5 && d3 >= 8.5 && d3 <= 11.2 {
				strand++
				continue
			}
		}
		coil++
	}

	pocketCount, hydroCount := 0, 0
	for i, a := range atoms {
		dx, dy, dz := a.X-pocketCenter[0], a.Y-pocketCenter[1], a.Z-pocketCenter[2]
		if math.Sqrt(dx*dx+dy*dy+dz*dz) <= pocketRadius {
			pocketCount++
			if i < len(resNames) && isHydrophobicRes(resNames[i]) {
				hydroCount++
			}
		}
	}

	vol := math.Round(float64(pocketCount)*9.66*10) / 10
	hydroRatio := 0.0
	if pocketCount > 0 {
		hydroRatio = math.Round((float64(hydroCount)/float64(pocketCount))*1000) / 10
	}
	// Composite druggability score (0..100): favors enclosed ~400-700 Å³ pockets with balanced 35-65% hydrophobicity
	volScore := math.Max(0, 1.0-math.Abs(vol-520.0)/600.0) * 55.0
	hydroScore := math.Max(0, 1.0-math.Abs(hydroRatio-48.0)/50.0) * 45.0
	score := math.Round((volScore+hydroScore)*10) / 10
	grade := "低成药性 (表浅口袋)"
	if score >= 75 {
		grade = "高成药性 (优质小分子靶点)"
	} else if score >= 55 {
		grade = "中等成药性 (可优化配体)"
	}

	return PocketDruggabilityReport{
		TotalResidues:       n,
		HelixPct:            math.Round((float64(helix)/float64(n))*1000) / 10,
		StrandPct:           math.Round((float64(strand)/float64(n))*1000) / 10,
		CoilPct:             math.Round((float64(coil)/float64(n))*1000) / 10,
		PocketResidues:      pocketCount,
		EstVolumeAng3:       vol,
		HydrophobicRatioPct: hydroRatio,
		DruggabilityScore:   score,
		Grade:               grade,
	}
}

// DetectedPocket represents an automatically discovered putative binding cavity
// identified purely from 3D Cα burial/concavity geometry and physicochemical lining.
type DetectedPocket struct {
	Rank                int        `json:"rank"`
	Center              [3]float64 `json:"center"`
	ResidueCount        int        `json:"residueCount"`
	ResidueSeqs         []int      `json:"residueSeqs"`
	EstVolumeAng3       float64    `json:"estVolumeAng3"`
	MeanBurialCount     float64    `json:"meanBurialCount"`
	HydrophobicRatioPct float64    `json:"hydrophobicRatioPct"`
	PolarRatioPct       float64    `json:"polarRatioPct"`
	ChargedRatioPct     float64    `json:"chargedRatioPct"`
	DruggabilityScore   float64    `json:"druggabilityScore"`
	Grade               string     `json:"grade"`
}

func isChargedRes(res string) bool {
	switch res {
	case "ASP", "GLU", "LYS", "ARG", "HIS":
		return true
	}
	return false
}

// DetectPockets identifies up to topK putative ligand-binding pockets on any
// protein structure using Cα neighbor-burial concavity and deterministic spatial clustering.
func DetectPockets(atoms []CA, resNames []string, resSeqs []int, topK int) []DetectedPocket {
	n := len(atoms)
	if n < 12 {
		return nil
	}
	if topK <= 0 {
		topK = 3
	}
	if topK > 10 {
		topK = 10
	}

	// Step 1: Compute 10 Å neighbor burial and local concavity vector for each residue.
	type cand struct {
		idx      int
		burial   int
		probe    [3]float64
		priority float64
	}
	cands := make([]cand, 0, n)
	for i := 0; i < n; i++ {
		burial := 0
		var sumX, sumY, sumZ float64
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			d := distCA(atoms[i], atoms[j])
			if d <= 10.0 {
				burial++
				sumX += atoms[j].X
				sumY += atoms[j].Y
				sumZ += atoms[j].Z
			}
		}
		// Putative pockets sit in the semi-buried concavity shell (not fully exposed loops,
		// not solid hydrophobic core).
		if burial < 8 || burial > 28 {
			continue
		}
		cx, cy, cz := sumX/float64(burial), sumY/float64(burial), sumZ/float64(burial)
		// Extrapolate 2.5 Å away from local neighbor centroid toward the open cavity.
		vx, vy, vz := atoms[i].X-cx, atoms[i].Y-cy, atoms[i].Z-cz
		vnorm := math.Sqrt(vx*vx + vy*vy + vz*vz)
		px, py, pz := atoms[i].X, atoms[i].Y, atoms[i].Z
		if vnorm > 1e-6 {
			px += 2.5 * vx / vnorm
			py += 2.5 * vy / vnorm
			pz += 2.5 * vz / vnorm
		}
		// Favor moderate-high burial (around 16 neighbors) and concave opening.
		burialWeight := 1.0 - math.Abs(float64(burial)-16.0)/16.0
		if burialWeight < 0.1 {
			burialWeight = 0.1
		}
		prio := burialWeight*10.0 + math.Min(vnorm, 5.0)
		cands = append(cands, cand{
			idx:      i,
			burial:   burial,
			probe:    [3]float64{px, py, pz},
			priority: prio,
		})
	}
	if len(cands) == 0 {
		return nil
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].priority != cands[j].priority {
			return cands[i].priority > cands[j].priority
		}
		return cands[i].idx < cands[j].idx
	})

	// Step 2: Deterministic greedy spatial clustering of cavity probes (min separation 10.5 Å).
	var centers [][3]float64
	for _, c := range cands {
		tooClose := false
		for _, ctr := range centers {
			dx, dy, dz := c.probe[0]-ctr[0], c.probe[1]-ctr[1], c.probe[2]-ctr[2]
			if math.Sqrt(dx*dx+dy*dy+dz*dz) < 10.5 {
				tooClose = true
				break
			}
		}
		if !tooClose {
			centers = append(centers, c.probe)
			if len(centers) >= topK*3 {
				break
			}
		}
	}

	// Step 3: Characterize each cavity pocket within 11.5 Å radius and rank by druggability score.
	pockets := make([]DetectedPocket, 0, len(centers))
	for _, ctr := range centers {
		var seqs []int
		hydro, charged, polar := 0, 0, 0
		burialSum := 0
		for i, a := range atoms {
			dx, dy, dz := a.X-ctr[0], a.Y-ctr[1], a.Z-ctr[2]
			if math.Sqrt(dx*dx+dy*dy+dz*dz) <= 11.5 {
				seq := i + 1
				if i < len(resSeqs) {
					seq = resSeqs[i]
				}
				seqs = append(seqs, seq)
				if i < len(resNames) {
					rn := resNames[i]
					if isHydrophobicRes(rn) {
						hydro++
					} else if isChargedRes(rn) {
						charged++
					} else {
						polar++
					}
				}
				// Local 10 Å burial for residue i
				bCount := 0
				for j := 0; j < n; j++ {
					if i != j && distCA(a, atoms[j]) <= 10.0 {
						bCount++
					}
				}
				burialSum += bCount
			}
		}
		cnt := len(seqs)
		if cnt < 6 {
			continue
		}
		rep := AnalyzeDruggability(atoms, resNames, ctr, 11.5)
		pockets = append(pockets, DetectedPocket{
			Center: [3]float64{
				math.Round(ctr[0]*100) / 100,
				math.Round(ctr[1]*100) / 100,
				math.Round(ctr[2]*100) / 100,
			},
			ResidueCount:        cnt,
			ResidueSeqs:         seqs,
			EstVolumeAng3:       rep.EstVolumeAng3,
			MeanBurialCount:     math.Round((float64(burialSum)/float64(cnt))*10) / 10,
			HydrophobicRatioPct: math.Round(float64(hydro)/float64(cnt)*1000) / 10,
			PolarRatioPct:       math.Round(float64(polar)/float64(cnt)*1000) / 10,
			ChargedRatioPct:     math.Round(float64(charged)/float64(cnt)*1000) / 10,
			DruggabilityScore:   rep.DruggabilityScore,
			Grade:               rep.Grade,
		})
	}

	sort.Slice(pockets, func(i, j int) bool {
		if pockets[i].DruggabilityScore != pockets[j].DruggabilityScore {
			return pockets[i].DruggabilityScore > pockets[j].DruggabilityScore
		}
		return pockets[i].EstVolumeAng3 > pockets[j].EstVolumeAng3
	})
	if len(pockets) > topK {
		pockets = pockets[:topK]
	}
	for i := range pockets {
		pockets[i].Rank = i + 1
	}
	return pockets
}

// DetectPocketsFromPDB parses backbone Cα atoms from a PDB string and runs DetectPockets.
func DetectPocketsFromPDB(pdbText string, topK int) []DetectedPocket {
	res := ParseBackboneFromPDB(pdbText)
	atoms := make([]CA, 0, len(res))
	names := make([]string, 0, len(res))
	seqs := make([]int, 0, len(res))
	for _, r := range res {
		if !r.HasCA {
			continue
		}
		atoms = append(atoms, CA{X: r.CA[0], Y: r.CA[1], Z: r.CA[2]})
		names = append(names, r.Res3)
		seqs = append(seqs, r.ResSeq)
	}
	return DetectPockets(atoms, names, seqs, topK)
}
