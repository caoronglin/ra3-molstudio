"""Exact Python mirror of Go's v13.2-biophys-evo biophysical engine and
16-dimensional feature extractor.

Maintains bit-for-bit numerical parity with `services/mol-core-go/internal/decision`
so calibrated parameters (`params.json`) and trained classifiers (`model_weights.json`)
transfer seamlessly to the zero-CGO Go production binary.
"""

from __future__ import annotations

import json
import math
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Dict, List, Optional, Tuple

MODEL_VERSION = "v13.2-biophys-evo"

CLASSES: List[str] = [
    "Core_Destabilizing",
    "Catalytic_Uncoupled",
    "Decoupled_Editing_Target",
    "Moderate_or_Neutral",
]

DISRUPTIVE_CLASSES = {"Core_Destabilizing", "Catalytic_Uncoupled"}

CANONICAL_FEATURE_NAMES: List[str] = [
    "burial_cn10",
    "pocket_dist_ang",
    "conservation",
    "in_idr",
    "in_nls",
    "is_catalytic_motif",
    "is_primary_catalytic",
    "blosum62",
    "grantham_dist",
    "delta_volume_a3",
    "delta_hydro",
    "delta_charge",
    "helix_propensity_ddg",
    "asymmetric_vol_ddg",
    "sub_severity",
    "catalytic_chem_mod",
]

# (Volume A^3, Kyte-Doolittle hydropathy, Charge pH 7.4, GComp, GPol, GVol)
AA_TABLE: Dict[str, Tuple[float, float, float, float, float, float]] = {
    "A": (88.6, 1.8, 0.0, 0.00, 8.1, 31.0),
    "R": (173.4, -4.5, 1.0, 0.65, 10.5, 124.0),
    "N": (114.1, -3.5, 0.0, 1.33, 11.6, 56.0),
    "D": (111.1, -3.5, -1.0, 1.38, 13.0, 54.0),
    "C": (108.5, 2.5, 0.0, 2.75, 5.5, 55.0),
    "Q": (143.8, -3.5, 0.0, 0.89, 10.5, 85.0),
    "E": (138.4, -3.5, -1.0, 0.92, 12.3, 83.0),
    "G": (60.1, -0.4, 0.0, 0.74, 9.0, 3.0),
    "H": (153.2, -3.2, 0.1, 0.58, 10.4, 96.0),
    "I": (166.7, 4.5, 0.0, 0.00, 5.2, 111.0),
    "L": (166.7, 3.8, 0.0, 0.00, 4.9, 111.0),
    "K": (168.6, -3.9, 1.0, 0.33, 11.3, 119.0),
    "M": (162.9, 1.9, 0.0, 0.00, 5.7, 105.0),
    "F": (189.9, 2.8, 0.0, 0.00, 5.2, 132.0),
    "P": (112.7, -1.6, 0.0, 0.39, 8.0, 32.5),
    "S": (89.0, -0.8, 0.0, 1.42, 9.2, 32.0),
    "T": (116.1, -0.7, 0.0, 0.71, 8.6, 61.0),
    "W": (227.8, -0.9, 0.0, 0.13, 5.4, 170.0),
    "Y": (193.6, -1.3, 0.0, 0.20, 6.2, 136.0),
    "V": (140.0, 4.2, 0.0, 0.00, 5.9, 84.0),
}

BLOSUM_ORDER = "ARNDCQEGHILKMFPSTWYV"
_BLOSUM_IDX = {ch: i for i, ch in enumerate(BLOSUM_ORDER)}
BLOSUM62_ROWS = [
    [4, -1, -2, -2, 0, -1, -1, 0, -2, -1, -1, -1, -1, -2, -1, 1, 0, -3, -2, 0],
    [-1, 5, 0, -2, -3, 1, 0, -2, 0, -3, -2, 2, -1, -3, -2, -1, -1, -3, -2, -3],
    [-2, 0, 6, 1, -3, 0, 0, 0, 1, -3, -3, 0, -2, -3, -2, 1, 0, -4, -2, -3],
    [-2, -2, 1, 6, -3, 0, 2, -1, -1, -3, -4, -1, -3, -3, -1, 0, -1, -4, -3, -3],
    [0, -3, -3, -3, 9, -3, -4, -3, -3, -1, -1, -3, -1, -2, -3, -1, -1, -2, -2, -1],
    [-1, 1, 0, 0, -3, 5, 2, -2, 0, -3, -2, 1, 0, -3, -1, 0, -1, -2, -1, -2],
    [-1, 0, 0, 2, -4, 2, 5, -2, 0, -3, -3, 1, -2, -3, -1, 0, -1, -3, -2, -2],
    [0, -2, 0, -1, -3, -2, -2, 6, -2, -4, -4, -2, -3, -3, -2, 0, -2, -2, -3, -3],
    [-2, 0, 1, -1, -3, 0, 0, -2, 8, -3, -3, -1, -2, -1, -2, -1, -2, -2, 2, -3],
    [-1, -3, -3, -3, -1, -3, -3, -4, -3, 4, 2, -3, 1, 0, -3, -2, -1, -3, -1, 3],
    [-1, -2, -3, -4, -1, -2, -3, -4, -3, 2, 4, -2, 2, 0, -3, -2, -1, -2, -1, 1],
    [-1, 2, 0, -1, -3, 1, 1, -2, -1, -3, -2, 5, -1, -3, -1, 0, -1, -3, -2, -2],
    [-1, -1, -2, -3, -1, 0, -2, -3, -2, 1, 2, -1, 5, 0, -2, -1, -1, -1, -1, 1],
    [-2, -3, -3, -3, -2, -3, -3, -3, -1, 0, 0, -3, 0, 6, -4, -2, -2, 1, 3, -1],
    [-1, -2, -2, -1, -3, -1, -1, -2, -2, -3, -3, -1, -2, -4, 7, -1, -1, -4, -3, -2],
    [1, -1, 1, 0, -1, 0, 0, 0, -1, -2, -2, 0, -1, -2, -1, 4, 1, -3, -2, -2],
    [0, -1, 0, -1, -1, -1, -1, -2, -2, -1, -1, -1, -1, -2, -1, 1, 5, -2, -2, 0],
    [-3, -3, -4, -4, -2, -2, -3, -2, -2, -3, -2, -3, -1, 1, -4, -3, -2, 11, 2, -3],
    [-2, -2, -2, -3, -2, -1, -2, -3, 2, -1, -1, -2, -1, 3, -3, -2, -2, 2, 7, -1],
    [0, -3, -3, -3, -1, -2, -2, -3, -3, 3, 1, -2, 1, -1, -2, -2, 0, -3, -1, 4],
]

PACE_SCHOLTZ_HELIX: Dict[str, float] = {
    "A": 0.00, "L": 0.21, "R": 0.21, "M": 0.24, "K": 0.26,
    "Q": 0.39, "E": 0.40, "I": 0.41, "W": 0.49, "S": 0.50,
    "Y": 0.53, "F": 0.54, "V": 0.61, "H": 0.61, "N": 0.65,
    "T": 0.66, "C": 0.68, "D": 0.69, "G": 1.00, "P": 3.16,
}

MJ_SCALE: Dict[str, float] = {
    "A": -0.25, "R": 0.58, "N": 0.49, "D": 0.62, "C": -0.78, "Q": 0.42, "E": 0.59,
    "G": 0.14, "H": 0.08, "I": -1.04, "L": -1.02, "K": 0.72, "M": -0.79, "F": -1.10,
    "P": 0.28, "S": 0.34, "T": 0.18, "W": -0.88, "Y": -0.52, "V": -0.89,
}


def go_round(x: float) -> float:
    """Round half away from zero, matching Go's math.Round."""
    if x >= 0.0:
        return math.floor(x + 0.5)
    return -math.floor(-x + 0.5)


def clamp(v: float, lo: float, hi: float) -> float:
    if v < lo:
        return lo
    if v > hi:
        return hi
    return go_round(v * 10.0) / 10.0


def parse_mutation_code(code: str) -> Tuple[str, int, str]:
    c = (code or "").strip().upper()
    if len(c) < 3:
        raise ValueError(f"invalid mutation code: {code}")
    wt, mt = c[0], c[-1]
    if wt not in AA_TABLE:
        raise ValueError(f"unknown wild-type amino acid: {wt}")
    if mt not in AA_TABLE:
        raise ValueError(f"unknown mutant amino acid: {mt}")
    pos = int(c[1:-1])
    if pos <= 0:
        raise ValueError(f"invalid residue position in {code}")
    return wt, pos, mt


def blosum62_score(wt: str, mt: str) -> int:
    i = _BLOSUM_IDX.get(wt, -1)
    j = _BLOSUM_IDX.get(mt, -1)
    if i < 0 or j < 0:
        return 0
    return BLOSUM62_ROWS[i][j]


def grantham_distance(wt: str, mt: str) -> float:
    if wt == mt:
        return 0.0
    p1 = AA_TABLE.get(wt)
    p2 = AA_TABLE.get(mt)
    if p1 is None or p2 is None:
        return 0.0
    dc = p1[3] - p2[3]
    dp = p1[4] - p2[4]
    dv = p1[5] - p2[5]
    d = 50.723 * math.sqrt(1.833 * dc * dc + 0.1018 * dp * dp + 0.000399 * dv * dv)
    return go_round(d * 10.0) / 10.0


def is_canonical_catalytic_site(pos: int) -> bool:
    return (108 <= pos <= 112) or pos in (146, 278, 304, 308)


def is_primary_catalytic_residue(pos: int) -> bool:
    return pos in (108, 110, 278, 304, 308)


def is_hydroxyl_pair(a: str, b: str) -> bool:
    return (a == "S" and b == "T") or (a == "T" and b == "S")


@dataclass
class ModelParams:
    """Exact Python mirror of Go's decision.ModelParams."""

    version: str = MODEL_VERSION
    cavityBase: float = 0.44
    cavitySlope: float = 1.2
    cavityMidpoint: float = 11.2
    burialCapCn10: float = 22.0
    cavityVolRate: float = 0.026
    stericVolRate: float = 0.036
    helixDdgScale: float = 0.65
    helixRiskScale: float = 10.5
    burialBaseCoeff: float = 50.0
    burialSevFloor: float = 0.58
    burialSevExp: float = 0.70
    cavityVolWeight: float = 19.0
    stericVolWeight: float = 23.0
    hydroRiskWeight: float = 13.0
    chargeRiskWeight: float = 11.0
    consRiskWeight: float = 9.0
    granthamRiskScale: float = 14.5
    evoPenScale: float = 1.40
    catModHydroxyl: float = 0.62
    catModConservative: float = 0.68
    coreFoldThresh: float = 70.0
    catProbThresh: float = 80.0
    catMaxFoldThresh: float = 55.0
    pocketMaxFold: float = 42.0
    decoupleMaxFold: float = 22.0
    moderateFoldThresh: float = 45.0

    def to_dict(self) -> Dict[str, object]:
        return asdict(self)

    def save(self, path: Path | str) -> None:
        p = Path(path)
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(json.dumps(self.to_dict(), indent=2) + "\n", encoding="utf-8")

    @classmethod
    def load(cls, path: Path | str) -> "ModelParams":
        raw = json.loads(Path(path).read_text(encoding="utf-8"))
        base = cls()
        for k, v in raw.items():
            if hasattr(base, k):
                setattr(base, k, v)
        base.validate()
        return base

    def validate(self) -> None:
        if self.burialCapCn10 <= 0:
            raise ValueError(f"burialCapCn10 must be > 0, got {self.burialCapCn10}")
        if not (0 < self.cavityBase < 1):
            raise ValueError(f"cavityBase must be in (0, 1), got {self.cavityBase}")
        if self.cavityVolRate <= 0 or self.stericVolRate < self.cavityVolRate:
            raise ValueError("Eriksson invariant violated: 0 < cavityVolRate <= stericVolRate")
        if not (0 <= self.burialSevFloor <= 1):
            raise ValueError("burialSevFloor must be in [0, 1]")
        if not (self.coreFoldThresh > self.moderateFoldThresh > self.decoupleMaxFold):
            raise ValueError("threshold ordering violated: core > moderate > decouple")
        if not (0 < self.catModHydroxyl <= 1 and 0 < self.catModConservative <= 1):
            raise ValueError("catalytic modulators must be in (0, 1]")


def evaluate_mutation(
    mutation: str,
    burial_cn10: int,
    pocket_dist_ang: float,
    conservation: float,
    in_idr: bool = False,
    in_nls: bool = False,
    plddt: Optional[float] = None,
    params: Optional[ModelParams] = None,
) -> Dict[str, object]:
    """Evaluate a single mutation with exact Go parity."""
    p = params or ModelParams()
    code = (mutation or "").strip().upper()
    wt, pos, mt = parse_mutation_code(code)
    b62 = blosum62_score(wt, mt)
    g_dist = grantham_distance(wt, mt)
    p1, p2 = AA_TABLE[wt], AA_TABLE[mt]
    d_vol = go_round((p2[0] - p1[0]) * 10.0) / 10.0
    d_hydro = go_round((p2[1] - p1[1]) * 100.0) / 100.0
    d_charge = go_round((p2[2] - p1[2]) * 10.0) / 10.0

    raw_burial = min(1.0, float(burial_cn10) / p.burialCapCn10)
    cavity_span = 1.0 - p.cavityBase
    cavity_factor = p.cavityBase + cavity_span / (
        1.0 + math.exp(-p.cavitySlope * (pocket_dist_ang - p.cavityMidpoint))
    )
    if is_canonical_catalytic_site(pos) and pocket_dist_ang <= 14.0:
        cavity_factor = min(cavity_factor, p.cavityBase + 0.02)
    eff_burial = raw_burial * cavity_factor

    vol_mag = abs(d_vol)
    asym_vol_rate = p.stericVolRate if d_vol > 0 else p.cavityVolRate
    asym_vol_ddg = go_round((eff_burial * vol_mag * asym_vol_rate) * 100.0) / 100.0

    helix_ddg = 0.0
    if not in_idr and not in_nls and wt != mt:
        d_helix = PACE_SCHOLTZ_HELIX[mt] - PACE_SCHOLTZ_HELIX[wt]
        if d_helix > 0:
            helix_ddg = go_round((eff_burial * d_helix * p.helixDdgScale) * 100.0) / 100.0

    if wt == mt:
        sub_severity = 0.0
    else:
        evo_norm = min(1.0, float(-b62) / 4.0) if b62 < 0 else 0.0
        vol_norm = min(1.0, (vol_mag * 1.2) / 45.0) if d_vol > 0 else min(1.0, vol_mag / 45.0)
        hydro_norm = min(1.0, abs(d_hydro) / 4.0)
        charge_norm = min(1.0, abs(d_charge))
        g_norm = min(1.0, g_dist / 150.0)
        sub_severity = min(
            1.0, 0.30 * g_norm + 0.25 * vol_norm + 0.20 * hydro_norm + 0.15 * charge_norm + 0.25 * evo_norm
        )
        if mt == "P" or (wt == "G" and vol_mag > 50.0):
            sub_severity = max(sub_severity, 0.85)
    sub_severity = go_round(sub_severity * 1000.0) / 1000.0

    evo_pen = float(-b62) * p.evoPenScale * eff_burial if b62 < 0 else 0.0
    grantham_term = (g_dist / 215.0) * p.granthamRiskScale * eff_burial

    if wt == mt:
        fold_risk = 3.0
        ddg = 0.0
    elif not in_idr and not in_nls:
        burial_base = (
            eff_burial
            * eff_burial
            * p.burialBaseCoeff
            * (p.burialSevFloor + (1.0 - p.burialSevFloor) * (sub_severity ** p.burialSevExp))
        )
        helix_risk = helix_ddg * p.helixRiskScale
        vol_weight = p.stericVolWeight if d_vol > 0 else p.cavityVolWeight
        fold_risk = clamp(
            burial_base
            + eff_burial * (vol_mag / 35.0) * vol_weight
            + eff_burial * (abs(d_hydro) / 4.5) * p.hydroRiskWeight
            + eff_burial * abs(d_charge) * p.chargeRiskWeight
            + eff_burial * conservation * p.consRiskWeight
            + grantham_term
            + evo_pen
            + helix_risk,
            3.0,
            98.0,
        )
        ddg = (
            go_round(
                (
                    asym_vol_ddg
                    + helix_ddg
                    + eff_burial * (abs(d_hydro) * 0.22 + abs(d_charge) * 0.52 + (g_dist / 215.0) * 0.45)
                    + eff_burial * eff_burial * conservation * 0.80 * sub_severity
                    + evo_pen * 0.025
                )
                * 100.0
            )
            / 100.0
        )
    else:
        fold_risk = clamp(4.2 + vol_mag * 0.10 + abs(d_charge) * 2.0 + (g_dist / 215.0) * 4.0, 3.0, 21.0)
        ddg = go_round((0.11 + vol_mag * 0.0035 + abs(d_charge) * 0.09 + (g_dist / 215.0) * 0.08) * 100.0) / 100.0

    cat_chem_mod = 1.0
    if wt == mt:
        cat_chem_mod = 0.0
    elif not is_primary_catalytic_residue(pos):
        if is_hydroxyl_pair(wt, mt) or (wt == "G" and mt == "A"):
            cat_chem_mod = p.catModHydroxyl
        elif b62 >= 1 and g_dist <= 45.0 and abs(d_charge) < 0.5:
            cat_chem_mod = p.catModConservative

    if wt == mt:
        cat_prob = 2.0
    elif is_canonical_catalytic_site(pos) or pocket_dist_ang <= 6.5:
        raw_cat = 66.0 + conservation * 31.0 + abs(d_charge) * 3.5
        cat_prob = clamp(raw_cat * cat_chem_mod, 2.0, 99.0)
    elif pocket_dist_ang <= 10.5:
        raw_cat = 50.0 + conservation * 30.0 + abs(d_charge) * 4.5 + vol_mag * 0.06
        cat_prob = clamp(raw_cat * cat_chem_mod, 2.0, 96.0)
    elif pocket_dist_ang <= 13.5:
        raw_cat = 28.0 + conservation * 24.0 + vol_mag * 0.08
        cat_prob = clamp(raw_cat * cat_chem_mod, 2.0, 88.0)
    elif fold_risk >= p.coreFoldThresh:
        cat_prob = clamp(66.0 + (fold_risk - p.coreFoldThresh) * 0.65, 2.0, 96.0)
    else:
        cat_prob = clamp(4.0 + max(0.0, 15.0 - pocket_dist_ang) * 1.1, 2.0, 35.0)

    nls_pen = 10.0 if (in_nls and abs(d_charge) > 0.5) else 0.0
    moon = clamp(100.0 - fold_risk * 0.90 - nls_pen, 5.0, 98.0)
    bonus = 18.0 if (in_idr or in_nls) else 0.0
    decouple = clamp((100.0 - fold_risk) * 0.52 + (100.0 - cat_prob) * 0.30 + bonus, 2.0, 98.0)

    conf = 0.0
    conf_avail = False
    if plddt is not None and plddt > 0:
        conf_avail = True
        if plddt >= 90.0:
            conf = 0.95
        elif plddt >= 70.0:
            conf = 0.88
        else:
            conf = 0.82

    class_code = "Moderate_or_Neutral"
    if fold_risk >= p.coreFoldThresh:
        class_code = "Core_Destabilizing"
    elif (
        cat_prob >= p.catProbThresh
        and fold_risk < p.catMaxFoldThresh
        and (is_canonical_catalytic_site(pos) or (pocket_dist_ang <= 6.5 and fold_risk < p.pocketMaxFold))
    ):
        class_code = "Catalytic_Uncoupled"
    elif (in_idr or in_nls) and fold_risk < p.decoupleMaxFold:
        class_code = "Decoupled_Editing_Target"

    pack_sub = clamp(
        eff_burial * eff_burial * 58.0 * (0.25 + 0.75 * sub_severity) + eff_burial * (vol_mag / 35.0) * 28.0,
        2.0,
        98.0,
    )
    phys_sub = clamp(
        eff_burial * ((g_dist / 215.0) * 55.0 + abs(d_charge) * 24.0 + (abs(d_hydro) / 4.5) * 22.0),
        2.0,
        98.0,
    )
    evo_sub = clamp(
        conservation * 55.0 * (0.30 + 0.70 * sub_severity) + max(0.0, float(-b62)) * 14.0 * eff_burial,
        2.0,
        98.0,
    )
    mean_sub = (pack_sub + phys_sub + evo_sub) / 3.0
    var_sub = (
        (pack_sub - mean_sub) ** 2 + (phys_sub - mean_sub) ** 2 + (evo_sub - mean_sub) ** 2
    ) / 3.0
    consensus = clamp(100.0 - math.sqrt(var_sub) * 1.35, 35.0, 99.0)

    mj_ddg = (
        go_round(
            (
                eff_burial * (abs(MJ_SCALE[mt] - MJ_SCALE[wt]) * 1.65 + max(0.0, MJ_SCALE[mt] - MJ_SCALE[wt]) * 0.95)
                + vol_mag * 0.016 * eff_burial
            )
            * 100.0
        )
        / 100.0
    )
    ddg_sigma = 0.38
    if in_idr or not conf_avail or conf < 0.85:
        ddg_sigma = 0.72
    elif p.moderateFoldThresh <= fold_risk < p.coreFoldThresh:
        ddg_sigma = 0.55

    return {
        "mutation": code,
        "position": pos,
        "blosum62": b62,
        "granthamDist": g_dist,
        "confidence": conf,
        "confidenceAvailable": conf_avail,
        "deltaVolumeA3": d_vol,
        "deltaHydro": d_hydro,
        "deltaCharge": d_charge,
        "ddgKcalMol": ddg,
        "ddgUncertainty": ddg_sigma,
        "mjContactDdg": mj_ddg,
        "packingSubScore": pack_sub,
        "physChemSubScore": phys_sub,
        "evoSubScore": evo_sub,
        "consensusAgreement": consensus,
        "foldDestabRisk": fold_risk,
        "catalyticDisruptProb": cat_prob,
        "moonlightingRetain": moon,
        "decoupleOpportunity": decouple,
        "classCode": class_code,
        "modelVersion": p.version or MODEL_VERSION,
        "biophysical": {
            "helixPropensityDdg": helix_ddg,
            "asymmetricVolDdg": asym_vol_ddg,
            "subSeverity": sub_severity,
            "catalyticChemMod": cat_chem_mod,
        },
    }


def extract_feature_vector(
    mutation: str,
    burial_cn10: int,
    pocket_dist_ang: float,
    conservation: float,
    in_idr: bool = False,
    in_nls: bool = False,
    plddt: Optional[float] = None,
) -> List[float]:
    """Return the canonical 16-feature vector matching Go's ExtractFeatureVector."""
    res = evaluate_mutation(
        mutation=mutation,
        burial_cn10=burial_cn10,
        pocket_dist_ang=pocket_dist_ang,
        conservation=conservation,
        in_idr=in_idr,
        in_nls=in_nls,
        plddt=plddt,
    )
    pos = int(res["position"])
    bp = res["biophysical"]
    return [
        float(burial_cn10),
        float(pocket_dist_ang),
        float(conservation),
        1.0 if in_idr else 0.0,
        1.0 if in_nls else 0.0,
        1.0 if is_canonical_catalytic_site(pos) else 0.0,
        1.0 if is_primary_catalytic_residue(pos) else 0.0,
        float(res["blosum62"]),
        float(res["granthamDist"]),
        float(res["deltaVolumeA3"]),
        float(res["deltaHydro"]),
        float(res["deltaCharge"]),
        float(bp["helixPropensityDdg"]),
        float(bp["asymmetricVolDdg"]),
        float(bp["subSeverity"]),
        float(bp["catalyticChemMod"]),
    ]
