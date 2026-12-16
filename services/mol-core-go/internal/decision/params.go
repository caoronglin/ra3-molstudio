package decision

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
)

// ModelParams externalizes the calibratable biophysical weights and decision
// thresholds of the v13.2-biophys-evo engine so training/calibration pipelines
// can optimize, audit, and serialize parameter sets without editing Go code.
type ModelParams struct {
	Version string `json:"version"`

	// Cavity & burial coupling
	CavityBase     float64 `json:"cavityBase"`     // default 0.44
	CavitySlope    float64 `json:"cavitySlope"`    // default 1.20
	CavityMidpoint float64 `json:"cavityMidpoint"` // default 11.20
	BurialCapCN10  float64 `json:"burialCapCn10"`  // default 22.0

	// Eriksson et al. (1992) asymmetric volume rates (kcal/mol per Å³)
	CavityVolRate float64 `json:"cavityVolRate"` // default 0.026 (-dV)
	StericVolRate float64 `json:"stericVolRate"` // default 0.036 (+dV)

	// Pace & Scholtz (1998) helix propensity coupling
	HelixDDGScale  float64 `json:"helixDdgScale"`  // default 0.65
	HelixRiskScale float64 `json:"helixRiskScale"` // default 10.5

	// Fold-destabilization risk weights
	BurialBaseCoeff   float64 `json:"burialBaseCoeff"`   // default 50.0
	BurialSevFloor    float64 `json:"burialSevFloor"`    // default 0.58
	BurialSevExp      float64 `json:"burialSevExp"`      // default 0.70
	CavityVolWeight   float64 `json:"cavityVolWeight"`   // default 19.0
	StericVolWeight   float64 `json:"stericVolWeight"`   // default 23.0
	HydroRiskWeight   float64 `json:"hydroRiskWeight"`   // default 13.0
	ChargeRiskWeight  float64 `json:"chargeRiskWeight"`  // default 11.0
	ConsRiskWeight    float64 `json:"consRiskWeight"`    // default 9.0
	GranthamRiskScale float64 `json:"granthamRiskScale"` // default 14.5
	EvoPenScale       float64 `json:"evoPenScale"`       // default 1.40

	// HAD-IIB catalytic chemical preservation modulators
	CatModHydroxyl     float64 `json:"catModHydroxyl"`     // default 0.62
	CatModConservative float64 `json:"catModConservative"` // default 0.68

	// Decision class thresholds
	CoreFoldThresh     float64 `json:"coreFoldThresh"`     // default 70.0
	CatProbThresh      float64 `json:"catProbThresh"`      // default 80.0
	CatMaxFoldThresh   float64 `json:"catMaxFoldThresh"`   // default 55.0
	PocketMaxFold      float64 `json:"pocketMaxFold"`      // default 42.0
	DecoupleMaxFold    float64 `json:"decoupleMaxFold"`    // default 22.0
	ModerateFoldThresh float64 `json:"moderateFoldThresh"` // default 45.0
}

// DefaultModelParams returns the canonical literature-grounded v13.2-biophys-evo
// parameter set.
func DefaultModelParams() ModelParams {
	return ModelParams{
		Version:            ModelVersion,
		CavityBase:         0.44,
		CavitySlope:        1.2,
		CavityMidpoint:     11.2,
		BurialCapCN10:      22.0,
		CavityVolRate:      0.026,
		StericVolRate:      0.036,
		HelixDDGScale:      0.65,
		HelixRiskScale:     10.5,
		BurialBaseCoeff:    50.0,
		BurialSevFloor:     0.58,
		BurialSevExp:       0.70,
		CavityVolWeight:    19.0,
		StericVolWeight:    23.0,
		HydroRiskWeight:    13.0,
		ChargeRiskWeight:   11.0,
		ConsRiskWeight:     9.0,
		GranthamRiskScale:  14.5,
		EvoPenScale:        1.40,
		CatModHydroxyl:     0.62,
		CatModConservative: 0.68,
		CoreFoldThresh:     70.0,
		CatProbThresh:      80.0,
		CatMaxFoldThresh:   55.0,
		PocketMaxFold:      42.0,
		DecoupleMaxFold:    22.0,
		ModerateFoldThresh: 45.0,
	}
}

// Validate enforces physical plausibility bounds on calibrated ModelParams.
func (p ModelParams) Validate() error {
	if p.BurialCapCN10 <= 0 {
		return fmt.Errorf("burialCapCn10 must be > 0, got %v", p.BurialCapCN10)
	}
	if p.CavityBase <= 0 || p.CavityBase >= 1 {
		return fmt.Errorf("cavityBase must be in (0, 1), got %v", p.CavityBase)
	}
	if p.CavityVolRate <= 0 || p.StericVolRate < p.CavityVolRate {
		return fmt.Errorf("Eriksson physical invariant violated: require 0 < cavityVolRate (%v) <= stericVolRate (%v)", p.CavityVolRate, p.StericVolRate)
	}
	if p.BurialSevFloor < 0 || p.BurialSevFloor > 1 {
		return fmt.Errorf("burialSevFloor must be in [0, 1], got %v", p.BurialSevFloor)
	}
	if p.CoreFoldThresh <= p.ModerateFoldThresh || p.ModerateFoldThresh <= p.DecoupleMaxFold {
		return fmt.Errorf("threshold ordering violated: core(%v) > moderate(%v) > decouple(%v)", p.CoreFoldThresh, p.ModerateFoldThresh, p.DecoupleMaxFold)
	}
	if p.CatModHydroxyl <= 0 || p.CatModHydroxyl > 1 || p.CatModConservative <= 0 || p.CatModConservative > 1 {
		return fmt.Errorf("catalytic modulators must be in (0, 1]")
	}
	return nil
}

// LoadModelParams reads and validates a calibrated ModelParams JSON file
// exported by the training framework.
func LoadModelParams(path string) (ModelParams, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ModelParams{}, fmt.Errorf("read model params %s: %w", path, err)
	}
	p := DefaultModelParams()
	if err := json.Unmarshal(raw, &p); err != nil {
		return ModelParams{}, fmt.Errorf("decode model params %s: %w", path, err)
	}
	if err := p.Validate(); err != nil {
		return ModelParams{}, fmt.Errorf("invalid model params %s: %w", path, err)
	}
	return p, nil
}

// EvaluateMutationWithParams evaluates a mutation using explicit calibrated
// biophysical parameters while preserving all physical invariants.
func EvaluateMutationWithParams(in MutationInput, p ModelParams) MutationDecision {
	code := strings.ToUpper(strings.TrimSpace(in.Mutation))
	wt, pos, mt, parseErr := ParseMutationCode(code)
	b62, gDist := 0, 0.0
	if parseErr == nil {
		b62 = BLOSUM62Score(wt, mt)
		gDist = GranthamDistance(wt, mt)
		if in.DeltaVolumeA3 == 0 && in.DeltaHydro == 0 && in.DeltaCharge == 0 {
			p1, p2 := AATable[wt], AATable[mt]
			in.DeltaVolumeA3 = math.Round((p2.Volume-p1.Volume)*10) / 10
			in.DeltaHydro = math.Round((p2.Hydropathy-p1.Hydropathy)*100) / 100
			in.DeltaCharge = math.Round((p2.Charge-p1.Charge)*10) / 10
		}
	}

	rawBurial := math.Min(1.0, float64(in.BurialCN10)/p.BurialCapCN10)
	cavitySpan := 1.0 - p.CavityBase
	cavityFactor := p.CavityBase + cavitySpan/(1.0+math.Exp(-p.CavitySlope*(in.PocketDistAng-p.CavityMidpoint)))
	if isCanonicalCatalyticSite(pos) && in.PocketDistAng <= 14.0 {
		cavityFactor = math.Min(cavityFactor, p.CavityBase+0.02)
	}
	effBurial := rawBurial * cavityFactor

	volMag := math.Abs(in.DeltaVolumeA3)
	asymVolRate := p.CavityVolRate
	if in.DeltaVolumeA3 > 0 {
		asymVolRate = p.StericVolRate
	}
	asymVolDDG := math.Round((effBurial*volMag*asymVolRate)*100) / 100

	helixDDG := 0.0
	if parseErr == nil && !in.InIDR && !in.InNLS && wt != mt {
		dHelix := paceScholtzHelix[mt] - paceScholtzHelix[wt]
		if dHelix > 0 {
			helixDDG = math.Round((effBurial*dHelix*p.HelixDDGScale)*100) / 100
		}
	}

	subSeverity := 0.0
	if parseErr == nil && wt == mt {
		subSeverity = 0.0
	} else {
		evoNorm := 0.0
		if b62 < 0 {
			evoNorm = math.Min(1.0, float64(-b62)/4.0)
		}
		volNorm := math.Min(1.0, volMag/45.0)
		if in.DeltaVolumeA3 > 0 {
			volNorm = math.Min(1.0, (volMag*1.2)/45.0)
		}
		hydroNorm := math.Min(1.0, math.Abs(in.DeltaHydro)/4.0)
		chargeNorm := math.Min(1.0, math.Abs(in.DeltaCharge))
		gNorm := math.Min(1.0, gDist/150.0)
		subSeverity = math.Min(1.0, 0.30*gNorm+0.25*volNorm+0.20*hydroNorm+0.15*chargeNorm+0.25*evoNorm)
		if parseErr == nil && (mt == 'P' || (wt == 'G' && volMag > 50)) {
			subSeverity = math.Max(subSeverity, 0.85)
		}
	}
	subSeverity = math.Round(subSeverity*1000) / 1000

	evoPen := 0.0
	if b62 < 0 {
		evoPen = float64(-b62) * p.EvoPenScale * effBurial
	}
	granthamTerm := (gDist / 215.0) * p.GranthamRiskScale * effBurial

	var foldRisk, ddg float64
	if parseErr == nil && wt == mt {
		foldRisk = 3.0
		ddg = 0.0
	} else if !in.InIDR && !in.InNLS {
		burialBase := effBurial * effBurial * p.BurialBaseCoeff * (p.BurialSevFloor + (1.0-p.BurialSevFloor)*math.Pow(subSeverity, p.BurialSevExp))
		helixRisk := helixDDG * p.HelixRiskScale
		volWeight := p.CavityVolWeight
		if in.DeltaVolumeA3 > 0 {
			volWeight = p.StericVolWeight
		}
		foldRisk = clamp(
			burialBase+
				effBurial*(volMag/35.0)*volWeight+
				effBurial*(math.Abs(in.DeltaHydro)/4.5)*p.HydroRiskWeight+
				effBurial*math.Abs(in.DeltaCharge)*p.ChargeRiskWeight+
				effBurial*in.Conservation*p.ConsRiskWeight+
				granthamTerm+evoPen+helixRisk,
			3, 98,
		)
		ddg = math.Round((asymVolDDG+helixDDG+effBurial*(math.Abs(in.DeltaHydro)*0.22+math.Abs(in.DeltaCharge)*0.52+(gDist/215.0)*0.45)+effBurial*effBurial*in.Conservation*0.80*subSeverity+evoPen*0.025)*100) / 100
	} else {
		foldRisk = clamp(4.2+volMag*0.10+math.Abs(in.DeltaCharge)*2.0+(gDist/215.0)*4.0, 3, 21)
		ddg = math.Round((0.11+volMag*0.0035+math.Abs(in.DeltaCharge)*0.09+(gDist/215.0)*0.08)*100) / 100
	}

	catChemMod := 1.0
	if parseErr == nil {
		if wt == mt {
			catChemMod = 0.0
		} else if !isPrimaryCatalyticResidue(pos) {
			if isHydroxylPair(wt, mt) || (wt == 'G' && mt == 'A') {
				catChemMod = p.CatModHydroxyl
			} else if b62 >= 1 && gDist <= 45.0 && math.Abs(in.DeltaCharge) < 0.5 {
				catChemMod = p.CatModConservative
			}
		}
	}

	var catProb float64
	if parseErr == nil && wt == mt {
		catProb = 2.0
	} else {
		switch {
		case isCanonicalCatalyticSite(pos) || in.PocketDistAng <= 6.5:
			rawCat := 66.0 + in.Conservation*31.0 + math.Abs(in.DeltaCharge)*3.5
			catProb = clamp(rawCat*catChemMod, 2, 99)
		case in.PocketDistAng <= 10.5:
			rawCat := 50.0 + in.Conservation*30.0 + math.Abs(in.DeltaCharge)*4.5 + volMag*0.06
			catProb = clamp(rawCat*catChemMod, 2, 96)
		case in.PocketDistAng <= 13.5:
			rawCat := 28.0 + in.Conservation*24.0 + volMag*0.08
			catProb = clamp(rawCat*catChemMod, 2, 88)
		case foldRisk >= p.CoreFoldThresh:
			catProb = clamp(66.0+(foldRisk-p.CoreFoldThresh)*0.65, 2, 96)
		default:
			catProb = clamp(4.0+math.Max(0.0, 15.0-in.PocketDistAng)*1.1, 2, 35)
		}
	}

	nlsPen := 0.0
	if in.InNLS && math.Abs(in.DeltaCharge) > 0.5 {
		nlsPen = 10.0
	}
	moon := clamp(100.0-foldRisk*0.90-nlsPen, 5, 98)
	bonus := 0.0
	if in.InIDR || in.InNLS {
		bonus = 18.0
	}
	decouple := clamp((100.0-foldRisk)*0.52+(100.0-catProb)*0.30+bonus, 2, 98)

	conf := 0.0
	confAvailable := false
	if in.PLDDT != nil && *in.PLDDT > 0 {
		confAvailable = true
		if *in.PLDDT >= 90 {
			conf = 0.95
		} else if *in.PLDDT >= 70 {
			conf = 0.88
		} else {
			conf = 0.82
		}
	}

	classCode := "Moderate_or_Neutral"
	cat, rec := "中性耐受位点", "折叠与催化扰动低，适合对照验证。"
	switch {
	case foldRisk >= p.CoreFoldThresh:
		classCode = "Core_Destabilizing"
		cat = "核心折叠禁区 (高危)"
		rec = "疏水核心失稳高危（如 A335T），育种编辑严格规避。"
	case catProb >= p.CatProbThresh && foldRisk < p.CatMaxFoldThresh && (isCanonicalCatalyticSite(pos) || (in.PocketDistAng <= 6.5 && foldRisk < p.PocketMaxFold)):
		classCode = "Catalytic_Uncoupled"
		cat = "催化解耦研究型"
		rec = "阻断酶活但保留核心折叠与核互作（如 D110E/D304N），推荐机理验证。"
	case (in.InIDR || in.InNLS) && foldRisk < p.DecoupleMaxFold:
		classCode = "Decoupled_Editing_Target"
		cat = "解耦育种优选靶点"
		rec = "保留 T6P 酶活，适合精准微调 IDR 磷酸化（S68/T27）或 NLS 电荷（K351）。"
	case foldRisk >= p.ModerateFoldThresh:
		classCode = "Moderate_or_Neutral"
		cat = "中危构象扰动"
		rec = "位于口袋壁或过渡区（如 R148A），需结合 MD 复核。"
	}

	packSub := clamp(effBurial*effBurial*58.0*(0.25+0.75*subSeverity)+effBurial*(volMag/35.0)*28.0, 2, 98)
	physSub := clamp(effBurial*((gDist/215.0)*55.0+math.Abs(in.DeltaCharge)*24.0+(math.Abs(in.DeltaHydro)/4.5)*22.0), 2, 98)
	evoSub := clamp(in.Conservation*55.0*(0.30+0.70*subSeverity)+math.Max(0, float64(-b62))*14.0*effBurial, 2, 98)
	meanSub := (packSub + physSub + evoSub) / 3.0
	varSub := ((packSub-meanSub)*(packSub-meanSub) + (physSub-meanSub)*(physSub-meanSub) + (evoSub-meanSub)*(evoSub-meanSub)) / 3.0
	consensus := clamp(100.0-math.Sqrt(varSub)*1.35, 35, 99)

	mjScale := map[byte]float64{
		'A': -0.25, 'R': 0.58, 'N': 0.49, 'D': 0.62, 'C': -0.78, 'Q': 0.42, 'E': 0.59,
		'G': 0.14, 'H': 0.08, 'I': -1.04, 'L': -1.02, 'K': 0.72, 'M': -0.79, 'F': -1.10,
		'P': 0.28, 'S': 0.34, 'T': 0.18, 'W': -0.88, 'Y': -0.52, 'V': -0.89,
	}
	mjDDG := math.Round((effBurial*(math.Abs(mjScale[mt]-mjScale[wt])*1.65+math.Max(0, mjScale[mt]-mjScale[wt])*0.95)+volMag*0.016*effBurial)*100) / 100
	ddgSigma := 0.38
	if in.InIDR || !confAvailable || conf < 0.85 {
		ddgSigma = 0.72
	} else if foldRisk >= p.ModerateFoldThresh && foldRisk < p.CoreFoldThresh {
		ddgSigma = 0.55
	}

	ver := p.Version
	if ver == "" {
		ver = ModelVersion
	}

	return MutationDecision{
		Mutation:             code,
		DescriptorSource:     "caller-supplied-descriptors",
		Position:             pos,
		BLOSUM62:             b62,
		GranthamDist:         gDist,
		Confidence:           conf,
		ConfidenceAvailable:  confAvailable,
		DeltaVolumeA3:        in.DeltaVolumeA3,
		DeltaHydro:           in.DeltaHydro,
		DeltaCharge:          in.DeltaCharge,
		DDGKcalMol:           ddg,
		DDGUncertainty:       ddgSigma,
		MJContactDDG:         mjDDG,
		PackingSubScore:      packSub,
		PhysChemSubScore:     physSub,
		EvoSubScore:          evoSub,
		ConsensusAgreement:   consensus,
		FoldDestabRisk:       foldRisk,
		CatalyticDisruptProb: catProb,
		MoonlightingRetain:   moon,
		DecoupleOpportunity:  decouple,
		ClassCode:            classCode,
		Category:             cat,
		Recommendation:       rec,
		ModelVersion:         ver,
		Biophysical: BiophysicalTerms{
			HelixPropensityDDG: helixDDG,
			AsymmetricVolDDG:   asymVolDDG,
			SubSeverity:        subSeverity,
			CatalyticChemMod:   catChemMod,
		},
	}
}
