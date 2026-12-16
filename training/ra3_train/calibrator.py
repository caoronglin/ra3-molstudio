"""Physics-guided biophysical parameter calibrator.

Optimizes bounded, interpretable `ModelParams` via SciPy global + local search
(`differential_evolution` + `Powell`) with L2 regularization toward literature
priors (`ModelParams()`), ensuring calibrated parameters remain physically
sound (e.g., Eriksson steric >= cavity, ordered class thresholds).
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Dict, List, Optional, Sequence, Tuple

import numpy as np
from scipy.optimize import differential_evolution, minimize

from .dataset import MutationRecord
from .metrics import evaluate_predictions
from .physics import CLASSES, ModelParams, evaluate_mutation


# Default bounded search space around literature priors.
DEFAULT_PARAM_SPECS: List[Tuple[str, float, float]] = [
    ("cavityBase", 0.34, 0.56),
    ("cavityMidpoint", 9.5, 13.0),
    ("cavityVolRate", 0.018, 0.034),
    ("stericVolRate", 0.028, 0.048),
    ("helixDdgScale", 0.40, 0.95),
    ("burialBaseCoeff", 40.0, 60.0),
    ("burialSevFloor", 0.42, 0.74),
    ("cavityVolWeight", 14.0, 24.0),
    ("stericVolWeight", 18.0, 29.0),
    ("catModHydroxyl", 0.45, 0.80),
    ("catModConservative", 0.50, 0.85),
    ("coreFoldThresh", 64.0, 76.0),
    ("catProbThresh", 72.0, 86.0),
    ("moderateFoldThresh", 38.0, 52.0),
]


@dataclass
class CalibrationConfig:
    param_names: Optional[List[str]] = None
    prior_reg: float = 0.12
    seed: int = 42
    max_iter: int = 25
    popsize: int = 8
    polish: bool = True
    version_tag: str = "v13.2-calibrated"


def predict_with_params(
    records: Sequence[MutationRecord],
    params: ModelParams,
) -> Tuple[List[str], List[float], List[Dict[str, object]]]:
    preds: List[str] = []
    scores: List[float] = []
    outputs: List[Dict[str, object]] = []
    for r in records:
        out = evaluate_mutation(
            mutation=r.mutation,
            burial_cn10=r.cn10,
            pocket_dist_ang=r.pocket_dist_ang,
            conservation=r.conservation,
            in_idr=r.in_idr,
            in_nls=r.in_nls,
            plddt=r.plddt,
            params=params,
        )
        preds.append(str(out["classCode"]))
        scores.append(max(float(out["foldDestabRisk"]), float(out["catalyticDisruptProb"]) * 0.85))
        outputs.append(out)
    return preds, scores, outputs


class BiophysicalCalibrator:
    """Calibrates interpretable ModelParams while preserving biophysical invariants."""

    def __init__(self, config: Optional[CalibrationConfig] = None) -> None:
        self.config = config or CalibrationConfig()
        self.prior = ModelParams()
        if self.config.param_names:
            spec_map = {name: (lo, hi) for name, lo, hi in DEFAULT_PARAM_SPECS}
            self.specs = [(name, *spec_map[name]) for name in self.config.param_names if name in spec_map]
        else:
            self.specs = list(DEFAULT_PARAM_SPECS)

    def _vector_to_params(self, vec: Sequence[float]) -> ModelParams:
        d = self.prior.to_dict()
        for (name, lo, hi), val in zip(self.specs, vec):
            d[name] = round(float(np.clip(val, lo, hi)), 4)
        # Enforce Eriksson physical ordering: steric >= cavity.
        if d["stericVolRate"] < d["cavityVolRate"]:
            d["stericVolRate"] = round(float(d["cavityVolRate"]) + 0.004, 4)
        if d["stericVolWeight"] < d["cavityVolWeight"]:
            d["stericVolWeight"] = round(float(d["cavityVolWeight"]) + 2.0, 4)
        # Enforce ordered decision thresholds.
        if d["coreFoldThresh"] <= d["moderateFoldThresh"] + 5.0:
            d["coreFoldThresh"] = round(float(d["moderateFoldThresh"]) + 8.0, 2)
        d["version"] = self.config.version_tag
        return ModelParams(**d)

    def _prior_vector(self) -> np.ndarray:
        d = self.prior.to_dict()
        return np.asarray([float(d[name]) for name, _, _ in self.specs], dtype=np.float64)

    def _loss(self, vec: Sequence[float], records: Sequence[MutationRecord]) -> float:
        params = self._vector_to_params(vec)
        try:
            params.validate()
        except ValueError:
            return 1e6

        preds, scores, outputs = predict_with_params(records, params)
        metrics = evaluate_predictions(records, preds, scores)
        macro_f1_4 = float(metrics["fourClass"]["macroF1"])
        acc_4 = float(metrics["fourClass"]["accuracyPct"]) / 100.0
        macro_f1_b = float(metrics["binary"]["macroF1"])
        rho = max(0.0, float(metrics["spearmanRho"]))

        # Smooth margin penalty so optimizer has informative gradients even on 100% dev sets.
        margin_pen = 0.0
        for r, out in zip(records, outputs):
            fr = float(out["foldDestabRisk"])
            cp = float(out["catalyticDisruptProb"])
            if r.expected_class == "Core_Destabilizing":
                margin_pen += max(0.0, (params.coreFoldThresh + 4.0) - fr) / 50.0
            elif r.expected_class == "Catalytic_Uncoupled":
                margin_pen += max(0.0, (params.catProbThresh + 3.0) - cp) / 50.0
                margin_pen += max(0.0, fr - (params.catMaxFoldThresh - 4.0)) / 50.0
            elif r.expected_class == "Decoupled_Editing_Target":
                margin_pen += max(0.0, fr - (params.decoupleMaxFold - 3.0)) / 50.0
            else:
                margin_pen += max(0.0, fr - (params.coreFoldThresh - 6.0)) / 50.0
        margin_pen /= max(1, len(records))

        # Normalized L2 prior penalty toward literature defaults.
        prior_vec = self._prior_vector()
        spans = np.asarray([max(1e-6, hi - lo) for _, lo, hi in self.specs], dtype=np.float64)
        rel_shift = (np.asarray(vec, dtype=np.float64) - prior_vec) / spans
        reg = self.config.prior_reg * float(np.mean(rel_shift * rel_shift))

        objective = (
            1.0
            - (0.45 * macro_f1_4 + 0.20 * acc_4 + 0.25 * macro_f1_b + 0.10 * rho)
            + 0.15 * margin_pen
            + reg
        )
        return float(objective)

    def fit(self, records: Sequence[MutationRecord]) -> Tuple[ModelParams, Dict[str, object]]:
        bounds = [(lo, hi) for _, lo, hi in self.specs]
        prior_vec = self._prior_vector()
        base_loss = self._loss(prior_vec, records)

        res = differential_evolution(
            lambda x: self._loss(x, records),
            bounds=bounds,
            seed=self.config.seed,
            maxiter=self.config.max_iter,
            popsize=self.config.popsize,
            polish=False,
            tol=1e-4,
        )
        best_x = res.x
        best_loss = float(res.fun)

        if self.config.polish:
            pol = minimize(
                lambda x: self._loss(x, records),
                best_x,
                method="Powell",
                bounds=bounds,
                options={"maxiter": 60},
            )
            if float(pol.fun) < best_loss:
                best_x = pol.x
                best_loss = float(pol.fun)

        # Keep literature prior if optimization did not improve objective.
        if base_loss <= best_loss:
            best_params = ModelParams(**self.prior.to_dict())
            best_params.version = self.config.version_tag
            best_loss = base_loss
        else:
            best_params = self._vector_to_params(best_x)

        preds, scores, _ = predict_with_params(records, best_params)
        train_metrics = evaluate_predictions(records, preds, scores)
        return best_params, {
            "baseLoss": round(base_loss, 5),
            "calibratedLoss": round(best_loss, 5),
            "optimizedParams": [name for name, _, _ in self.specs],
            "trainMetrics": train_metrics,
        }
