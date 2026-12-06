package qc

import "math"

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
