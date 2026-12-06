package decision

import (
	"fmt"
	"sort"
)

var StandardAA20 = []byte("ACDEFGHIKLMNPQRSTVWY")

type DMSCell struct {
	Position      int     `json:"position"`
	WildType      string  `json:"wildType"`
	Mutant        string  `json:"mutant"`
	Mutation      string  `json:"mutation"`
	BLOSUM62      int     `json:"blosum62"`
	PLDDT         float64 `json:"plddt"`
	CN10          int     `json:"cn10"`
	FoldRisk      float64 `json:"foldRisk"`
	CatDisrupt    float64 `json:"catDisrupt"`
	MoonKeep      float64 `json:"moonKeep"`
	DecoupleScore float64 `json:"decoupleScore"`
	DDG           float64 `json:"ddg"`
	Tier          string  `json:"tier"`
}

type DMSMatrixResult struct {
	StartPos   int       `json:"startPos"`
	EndPos     int       `json:"endPos"`
	Alphabet   string    `json:"alphabet"`
	Sequence   string    `json:"sequence"`
	TotalCells int       `json:"totalCells"`
	Cells      []DMSCell `json:"cells"`
	TopPareto  []DMSCell `json:"topPareto"`
}

// RealWTAt returns the 100% UniProt-verified wild-type amino acid at position pos (1..361) of ZmRA3 (Q1W5S8).
func RealWTAt(pos int) byte {
	if pos >= 1 && pos <= 361 {
		return ZmRA3RealProfile[pos].AA
	}
	return 'A'
}

// ComputeDMSMatrix runs full 20-AA in-silico deep mutational scanning over [startPos, endPos] (clamped to max 40 positions per call)
// using real UniProt Q1W5S8 wild-type identities, real AF-Q1W5S8.pdb burial/pocket coordinates, and real ClustalO conservation.
func ComputeDMSMatrix(startPos, endPos int) DMSMatrixResult {
	if startPos < 1 {
		startPos = 1
	}
	if endPos < startPos {
		endPos = startPos + 15
	}
	if endPos > 361 {
		endPos = 361
	}
	if endPos-startPos > 40 {
		endPos = startPos + 40
	}

	var cells []DMSCell
	var candidates []DMSCell
	winSeq := make([]byte, 0, endPos-startPos+1)

	for pos := startPos; pos <= endPos; pos++ {
		site := ZmRA3RealProfile[pos]
		wt := site.AA
		winSeq = append(winSeq, wt)
		inIDR := pos <= 95
		inNLS := pos >= 350 && pos <= 356

		for _, mut := range StandardAA20 {
			mutCode := fmt.Sprintf("%c%d%c", wt, pos, mut)
			if mut == wt {
				cells = append(cells, DMSCell{
					Position: pos, WildType: string(wt), Mutant: string(mut), Mutation: mutCode,
					BLOSUM62: BLOSUM62Score(wt, wt), PLDDT: site.PLDDT, CN10: site.CN10,
					FoldRisk: 0, CatDisrupt: 0, MoonKeep: 100, DecoupleScore: 50, DDG: 0, Tier: "野生型 (WT)",
				})
				continue
			}
			out, err := EvaluateAnyMutation(mutCode, site.CN10, site.PocketDistAng, site.Conservation, inIDR, inNLS)
			if err != nil {
				continue
			}
			cell := DMSCell{
				Position:      pos,
				WildType:      string(wt),
				Mutant:        string(mut),
				Mutation:      mutCode,
				BLOSUM62:      out.BLOSUM62,
				PLDDT:         site.PLDDT,
				CN10:          site.CN10,
				FoldRisk:      out.FoldDestabRisk,
				CatDisrupt:    out.CatalyticDisruptProb,
				MoonKeep:      out.MoonlightingRetain,
				DecoupleScore: out.DecoupleOpportunity,
				DDG:           out.DDGKcalMol,
				Tier:          out.Category,
			}
			cells = append(cells, cell)
			if cell.FoldRisk <= 28.0 && cell.DecoupleScore >= 70.0 {
				candidates = append(candidates, cell)
			}
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].DecoupleScore != candidates[j].DecoupleScore {
			return candidates[i].DecoupleScore > candidates[j].DecoupleScore
		}
		if candidates[i].FoldRisk != candidates[j].FoldRisk {
			return candidates[i].FoldRisk < candidates[j].FoldRisk
		}
		return candidates[i].BLOSUM62 > candidates[j].BLOSUM62
	})
	if len(candidates) > 12 {
		candidates = candidates[:12]
	}

	return DMSMatrixResult{
		StartPos:   startPos,
		EndPos:     endPos,
		Alphabet:   string(StandardAA20),
		Sequence:   string(winSeq),
		TotalCells: len(cells),
		Cells:      cells,
		TopPareto:  candidates,
	}
}
