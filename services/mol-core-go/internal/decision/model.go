package decision

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// AAProp stores Zamyatnin sidechain volume (Å³), Kyte-Doolittle hydropathy, pH 7.4 formal charge,
// and Grantham (1974) composition (c), polarity (p), and molecular volume (v).
type AAProp struct {
	Volume     float64
	Hydropathy float64
	Charge     float64
	GComp      float64
	GPol       float64
	GVol       float64
}

var AATable = map[byte]AAProp{
	'A': {88.6, 1.8, 0.0, 0.00, 8.1, 31}, 'R': {173.4, -4.5, 1.0, 0.65, 10.5, 124},
	'N': {114.1, -3.5, 0.0, 1.33, 11.6, 56}, 'D': {111.1, -3.5, -1.0, 1.38, 13.0, 54},
	'C': {108.5, 2.5, 0.0, 2.75, 5.5, 55}, 'Q': {143.8, -3.5, 0.0, 0.89, 10.5, 85},
	'E': {138.4, -3.5, -1.0, 0.92, 12.3, 83}, 'G': {60.1, -0.4, 0.0, 0.74, 9.0, 3},
	'H': {153.2, -3.2, 0.1, 0.58, 10.4, 96}, 'I': {166.7, 4.5, 0.0, 0.00, 5.2, 111},
	'L': {166.7, 3.8, 0.0, 0.00, 4.9, 111}, 'K': {168.6, -3.9, 1.0, 0.33, 11.3, 119},
	'M': {162.9, 1.9, 0.0, 0.00, 5.7, 105}, 'F': {189.9, 2.8, 0.0, 0.00, 5.2, 132},
	'P': {112.7, -1.6, 0.0, 0.39, 8.0, 32.5}, 'S': {89.0, -0.8, 0.0, 1.42, 9.2, 32},
	'T': {116.1, -0.7, 0.0, 0.71, 8.6, 61}, 'W': {227.8, -0.9, 0.0, 0.13, 5.4, 170},
	'Y': {193.6, -1.3, 0.0, 0.20, 6.2, 136}, 'V': {140.0, 4.2, 0.0, 0.00, 5.9, 84},
}

// GranthamDistance computes the exact Grantham (1974, Science 185:862) physicochemical substitution distance (0..215).
func GranthamDistance(wt, mt byte) float64 {
	if wt == mt {
		return 0
	}
	p1, ok1 := AATable[wt]
	p2, ok2 := AATable[mt]
	if !ok1 || !ok2 {
		return 0
	}
	dc := p1.GComp - p2.GComp
	dp := p1.GPol - p2.GPol
	dv := p1.GVol - p2.GVol
	d := 50.723 * math.Sqrt(1.833*dc*dc+0.1018*dp*dp+0.000399*dv*dv)
	return math.Round(d*10) / 10
}

// Standard NCBI BLOSUM62 evolutionary log-odds matrix (order: ARNDCQEGHILKMFPSTWYV).
const blosumOrder = "ARNDCQEGHILKMFPSTWYV"

// BLOSUMOrderForWeb exposes the canonical amino-acid order for generated assets.
func BLOSUMOrderForWeb() string { return blosumOrder }

var blosum62Rows = [20][20]int{
	{4, -1, -2, -2, 0, -1, -1, 0, -2, -1, -1, -1, -1, -2, -1, 1, 0, -3, -2, 0},
	{-1, 5, 0, -2, -3, 1, 0, -2, 0, -3, -2, 2, -1, -3, -2, -1, -1, -3, -2, -3},
	{-2, 0, 6, 1, -3, 0, 0, 0, 1, -3, -3, 0, -2, -3, -2, 1, 0, -4, -2, -3},
	{-2, -2, 1, 6, -3, 0, 2, -1, -1, -3, -4, -1, -3, -3, -1, 0, -1, -4, -3, -3},
	{0, -3, -3, -3, 9, -3, -4, -3, -3, -1, -1, -3, -1, -2, -3, -1, -1, -2, -2, -1},
	{-1, 1, 0, 0, -3, 5, 2, -2, 0, -3, -2, 1, 0, -3, -1, 0, -1, -2, -1, -2},
	{-1, 0, 0, 2, -4, 2, 5, -2, 0, -3, -3, 1, -2, -3, -1, 0, -1, -3, -2, -2},
	{0, -2, 0, -1, -3, -2, -2, 6, -2, -4, -4, -2, -3, -3, -2, 0, -2, -2, -3, -3},
	{-2, 0, 1, -1, -3, 0, 0, -2, 8, -3, -3, -1, -2, -1, -2, -1, -2, -2, 2, -3},
	{-1, -3, -3, -3, -1, -3, -3, -4, -3, 4, 2, -3, 1, 0, -3, -2, -1, -3, -1, 3},
	{-1, -2, -3, -4, -1, -2, -3, -4, -3, 2, 4, -2, 2, 0, -3, -2, -1, -2, -1, 1},
	{-1, 2, 0, -1, -3, 1, 1, -2, -1, -3, -2, 5, -1, -3, -1, 0, -1, -3, -2, -2},
	{-1, -1, -2, -3, -1, 0, -2, -3, -2, 1, 2, -1, 5, 0, -2, -1, -1, -1, -1, 1},
	{-2, -3, -3, -3, -2, -3, -3, -3, -1, 0, 0, -3, 0, 6, -4, -2, -2, 1, 3, -1},
	{-1, -2, -2, -1, -3, -1, -1, -2, -2, -3, -3, -1, -2, -4, 7, -1, -1, -4, -3, -2},
	{1, -1, 1, 0, -1, 0, 0, 0, -1, -2, -2, 0, -1, -2, -1, 4, 1, -3, -2, -2},
	{0, -1, 0, -1, -1, -1, -1, -2, -2, -1, -1, -1, -1, -2, -1, 1, 5, -2, -2, 0},
	{-3, -3, -4, -4, -2, -2, -3, -2, -2, -3, -2, -3, -1, 1, -4, -3, -2, 11, 2, -3},
	{-2, -2, -2, -3, -2, -1, -2, -3, 2, -1, -1, -2, -1, 3, -3, -2, -2, 2, 7, -1},
	{0, -3, -3, -3, -1, -2, -2, -3, -3, 3, 1, -2, 1, -1, -2, -2, 0, -3, -1, 4},
}

// Pace & Scholtz (1998, Biophys J 75:422-427) experimental alpha-helix propensity scale
// in kcal/mol relative to Alanine (0.00). Higher values indicate greater helix destabilization.
var paceScholtzHelix = map[byte]float64{
	'A': 0.00, 'L': 0.21, 'R': 0.21, 'M': 0.24, 'K': 0.26,
	'Q': 0.39, 'E': 0.40, 'I': 0.41, 'W': 0.49, 'S': 0.50,
	'Y': 0.53, 'F': 0.54, 'V': 0.61, 'H': 0.61, 'N': 0.65,
	'T': 0.66, 'C': 0.68, 'D': 0.69, 'G': 1.00, 'P': 3.16,
}

func isHydroxylPair(a, b byte) bool {
	return (a == 'S' && b == 'T') || (a == 'T' && b == 'S')
}

func isSameChargePair(a, b byte) bool {
	return (a == 'D' && b == 'E') || (a == 'E' && b == 'D') ||
		(a == 'K' && b == 'R') || (a == 'R' && b == 'K')
}

// isPrimaryCatalyticResidue identifies the strict nucleophilic, acid-base, and
// Mg2+-coordinating residues of HAD-IIB TPP (D108/D110 Motif I, K278 Motif III,
// D304/D308 Motif IV) where even a +1.5 A side-chain length shift disrupts catalysis.
func isPrimaryCatalyticResidue(pos int) bool {
	return pos == 108 || pos == 110 || pos == 278 || pos == 304 || pos == 308
}

func BLOSUM62Score(wt, mt byte) int {
	i := strings.IndexByte(blosumOrder, wt)
	j := strings.IndexByte(blosumOrder, mt)
	if i < 0 || j < 0 {
		return 0
	}
	return blosum62Rows[i][j]
}

type MutationInput struct {
	Mutation      string  `json:"mutation"`
	PocketDistAng float64 `json:"pocketDistAng"`
	BurialCN10    int     `json:"burialCn10"`
	Conservation  float64 `json:"conservation"`
	DeltaVolumeA3 float64 `json:"deltaVolumeA3"`
	DeltaHydro    float64 `json:"deltaHydro"`
	DeltaCharge   float64 `json:"deltaCharge"`
	InIDR         bool    `json:"inIdr"`
	InNLS         bool    `json:"inNls"`
	// PLDDT must be supplied by the caller for non-Q1W5S8 structures. A nil
	// value makes confidence explicitly unavailable instead of borrowing the
	// ZmRA3 AlphaFold B-factor.
	PLDDT *float64 `json:"plddt,omitempty"`
}

type MutationDecision struct {
	Mutation             string           `json:"mutation"`
	DescriptorSource     string           `json:"descriptorSource"`
	Position             int              `json:"position"`
	BLOSUM62             int              `json:"blosum62"`
	GranthamDist         float64          `json:"granthamDist"`
	Confidence           float64          `json:"confidence"`
	ConfidenceAvailable  bool             `json:"confidenceAvailable"`
	DeltaVolumeA3        float64          `json:"deltaVolumeA3"`
	DeltaHydro           float64          `json:"deltaHydro"`
	DeltaCharge          float64          `json:"deltaCharge"`
	DDGKcalMol           float64          `json:"ddgKcalMol"`
	DDGUncertainty       float64          `json:"ddgUncertainty"`
	MJContactDDG         float64          `json:"mjContactDdg"`
	PackingSubScore      float64          `json:"packingSubScore"`
	PhysChemSubScore     float64          `json:"physChemSubScore"`
	EvoSubScore          float64          `json:"evoSubScore"`
	ConsensusAgreement   float64          `json:"consensusAgreement"`
	FoldDestabRisk       float64          `json:"foldDestabRisk"`
	CatalyticDisruptProb float64          `json:"catalyticDisruptProb"`
	MoonlightingRetain   float64          `json:"moonlightingRetain"`
	DecoupleOpportunity  float64          `json:"decoupleOpportunity"`
	ClassCode            string           `json:"classCode"`
	Category             string           `json:"category"`
	Recommendation       string           `json:"recommendation"`
	ModelVersion         string           `json:"modelVersion,omitempty"`
	Biophysical          BiophysicalTerms `json:"biophysical,omitempty"`
	External             *ExternalScore   `json:"external,omitempty"`
}

type BreedingWeights struct {
	Yield   float64 `json:"yield"`
	Drought float64 `json:"drought"`
	Safety  float64 `json:"safety"`
}

type TargetScore struct {
	Name  string  `json:"name"`
	Mut   string  `json:"mut"`
	Edit  string  `json:"edit"`
	Score float64 `json:"score"`
}

type ResidueProfilePoint struct {
	Position            int     `json:"position"`
	WildType            string  `json:"wildType"`
	Domain              string  `json:"domain"`
	PLDDT               float64 `json:"plddt"`
	CN10                int     `json:"cn10"`
	PocketDistAng       float64 `json:"pocketDistAng"`
	Conservation        float64 `json:"conservation"`
	FoldDestabRisk      float64 `json:"foldDestabRisk"`
	DecoupleOpportunity float64 `json:"decoupleOpportunity"`
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return math.Round(v*10) / 10
}

func ParseMutationCode(code string) (wt byte, pos int, mt byte, err error) {
	c := strings.ToUpper(strings.TrimSpace(code))
	if len(c) < 3 {
		return 0, 0, 0, fmt.Errorf("invalid mutation code: %s", code)
	}
	wt, mt = c[0], c[len(c)-1]
	if _, ok := AATable[wt]; !ok {
		return 0, 0, 0, fmt.Errorf("unknown wild-type amino acid: %c", wt)
	}
	if _, ok := AATable[mt]; !ok {
		return 0, 0, 0, fmt.Errorf("unknown mutant amino acid: %c", mt)
	}
	pos, err = strconv.Atoi(c[1 : len(c)-1])
	if err != nil || pos <= 0 {
		return 0, 0, 0, fmt.Errorf("invalid residue position in %s", code)
	}
	return wt, pos, mt, nil
}

func EvaluateAnyMutation(code string, cn10 int, pocketDist, cons float64, inIDR, inNLS bool) (MutationDecision, error) {
	return evaluateAnyMutation(code, cn10, pocketDist, cons, inIDR, inNLS, nil)
}

// EvaluateAnyMutationWithPLDDT is the explicit-input form used by the HTTP
// API. plddt=nil means unavailable, never a silent ZmRA3 default.
func EvaluateAnyMutationWithPLDDT(code string, cn10 int, pocketDist, cons float64, inIDR, inNLS bool, plddt *float64) (MutationDecision, error) {
	return evaluateAnyMutation(code, cn10, pocketDist, cons, inIDR, inNLS, plddt)
}

func evaluateAnyMutation(code string, cn10 int, pocketDist, cons float64, inIDR, inNLS bool, plddt *float64) (MutationDecision, error) {
	wt, pos, mt, err := ParseMutationCode(code)
	if err != nil {
		return MutationDecision{}, err
	}
	p1, p2 := AATable[wt], AATable[mt]
	in := MutationInput{
		Mutation:      strings.ToUpper(strings.TrimSpace(code)),
		PocketDistAng: pocketDist,
		BurialCN10:    cn10,
		Conservation:  cons,
		DeltaVolumeA3: math.Round((p2.Volume-p1.Volume)*10) / 10,
		DeltaHydro:    math.Round((p2.Hydropathy-p1.Hydropathy)*100) / 100,
		DeltaCharge:   math.Round((p2.Charge-p1.Charge)*10) / 10,
		InIDR:         inIDR,
		InNLS:         inNLS,
		PLDDT:         plddt,
	}
	res := EvaluateMutation(in)
	res.Position = pos
	return res, nil
}

// EvaluateZmRA3Mutation automatically populates exact AF-Q1W5S8.pdb & ClustalO descriptors for pos 1..361.
func EvaluateZmRA3Mutation(code string) (MutationDecision, error) {
	wt, pos, _, err := ParseMutationCode(code)
	if err != nil {
		return MutationDecision{}, err
	}
	if pos < 1 || pos > 361 {
		return MutationDecision{}, fmt.Errorf("position %d out of ZmRA3 range [1..361]", pos)
	}
	site := ZmRA3RealProfile[pos]
	if site.AA != wt {
		return MutationDecision{}, fmt.Errorf("wild-type residue mismatch for %s: Q1W5S8 position %d is %c, not %c", code, pos, site.AA, wt)
	}
	plddt := site.PLDDT
	res, err := EvaluateAnyMutationWithPLDDT(code, site.CN10, site.PocketDistAng, site.Conservation, pos <= 95, pos >= 350 && pos <= 356, &plddt)
	if err == nil {
		res.DescriptorSource = ZmRA3ConservationSource
	}
	return res, err
}

// isCanonicalCatalyticSite checks HAD Motif I (108-112 DYDGT), Motif II (146), Motif III (278), Motif IV (304/308).
func isCanonicalCatalyticSite(pos int) bool {
	return (pos >= 108 && pos <= 112) || pos == 146 || pos == 278 || pos == 304 || pos == 308
}

// EvaluateMutation runs the calibrated v13.2 first-principles biophysical + evolutionary model
// (Eriksson asymmetric cavity/steric volume, Pace-Scholtz helix propensity, BLOSUM62 + Grantham,
// smooth active-site cavity attenuation, and catalytic functional-group preservation).
func EvaluateMutation(in MutationInput) MutationDecision {
	return EvaluateMutationWithParams(in, DefaultModelParams())
}

func ScanZmRA3Profile() []ResidueProfilePoint {
	out := make([]ResidueProfilePoint, 0, 361)
	for pos := 1; pos <= 361; pos++ {
		site := ZmRA3RealProfile[pos]
		domain := "HAD Core"
		inIDR, inNLS := false, false
		switch {
		case pos <= 95:
			domain, inIDR = "N-term IDR", true
		case pos >= 350 && pos <= 356:
			domain, inNLS = "C-term NLS", true
		case pos >= 108 && pos <= 112:
			domain = "HAD Motif I"
		case pos >= 303 && pos <= 308:
			domain = "HAD Motif IV"
		}
		probeMut := byte('A')
		if site.AA == 'A' {
			probeMut = 'T'
		}
		res, err := EvaluateAnyMutation(
			fmt.Sprintf("%c%d%c", site.AA, pos, probeMut),
			site.CN10, site.PocketDistAng, site.Conservation, inIDR, inNLS,
		)
		if err != nil {
			continue
		}
		out = append(out, ResidueProfilePoint{
			Position:            pos,
			WildType:            string(site.AA),
			Domain:              domain,
			PLDDT:               site.PLDDT,
			CN10:                site.CN10,
			PocketDistAng:       site.PocketDistAng,
			Conservation:        site.Conservation,
			FoldDestabRisk:      res.FoldDestabRisk,
			DecoupleOpportunity: res.DecoupleOpportunity,
		})
	}
	return out
}

func RankBreedingTargets(w BreedingWeights) []TargetScore {
	sum := w.Yield + w.Drought + w.Safety
	if sum <= 0 {
		w = BreedingWeights{Yield: 40, Drought: 35, Safety: 25}
		sum = 100
	}
	cands := []struct {
		name, mut, edit string
		y, d, s         float64
	}{
		{"N端 IDR 磷酸化 (S68D/T27D)", "S68D", "PE/ABE", 88, 96, 95},
		{"C端 NLS 电荷 (K351A)", "K351A", "CBE/ABE", 92, 94, 90},
		{"催化解耦对照 (D110E)", "D110E", "机理验证", 72, 28, 82},
		{"核心折叠禁区 (A335T)", "A335T", "严格规避", 15, 20, 6},
	}
	out := make([]TargetScore, 0, len(cands))
	for _, c := range cands {
		sc := (c.y*w.Yield + c.d*w.Drought + c.s*w.Safety) / sum
		out = append(out, TargetScore{Name: c.name, Mut: c.mut, Edit: c.edit, Score: math.Round(sc*10) / 10})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}
