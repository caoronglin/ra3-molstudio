"""End-to-end reproducible training, cross-validation, artifact export,
and locked holdout evaluation pipeline.
"""

from __future__ import annotations

import csv
import datetime
import hashlib
import json
import subprocess
from pathlib import Path
from typing import Dict, List, Optional, Sequence

import numpy as np

from .calibrator import BiophysicalCalibrator, CalibrationConfig, predict_with_params
from .dataset import (
    MutationRecord,
    assert_no_holdout_leakage,
    dataset_sha256,
    load_dataset,
    make_cv_splits,
    records_to_xy,
)
from .metrics import evaluate_predictions
from .ml_models import BaseLearnedClassifier, LinearSoftmaxClassifier, MLPClassifier
from .physics import CLASSES, ModelParams, evaluate_mutation


def _git_head(repo_root: Path) -> str:
    try:
        out = subprocess.check_output(
            ["git", "-C", str(repo_root), "rev-parse", "--short", "HEAD"],
            stderr=subprocess.DEVNULL,
            text=True,
        ).strip()
        return out
    except Exception:
        return "unknown"


def _file_sha256(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _write_predictions_csv(
    path: Path,
    records: Sequence[MutationRecord],
    preds: Sequence[str],
    scores: Sequence[float],
    folds: Optional[Sequence[int]] = None,
) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", encoding="utf-8", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["mutation", "position", "expectedClass", "predictedClass", "expectedBinary", "score", "fold", "correct"])
        for i, (r, p, s) in enumerate(zip(records, preds, scores)):
            fold = folds[i] if folds is not None else -1
            w.writerow([r.mutation, r.position, r.expected_class, p, r.expected_binary, round(float(s), 3), fold, int(r.expected_class == p)])


def _write_markdown_report(path: Path, title: str, summary: Dict[str, object]) -> None:
    cv = summary.get("cvMetrics") or {}
    ho = summary.get("holdoutMetrics")
    lines = [
        f"# {title}",
        "",
        f"- **Timestamp (UTC)**: `{summary['timestampUtc']}`",
        f"- **Git Commit**: `{summary['gitCommit']}`",
        f"- **Train Dataset**: `{summary['trainDataset']}` (n={summary['trainCount']})",
        f"- **CV Strategy**: `{summary['cvStrategy']}` ({summary['cvFolds']} folds)",
        f"- **Leakage Audit**: `{summary['leakageAudit']['status']}` (mutation overlap={len(summary['leakageAudit']['mutationOverlap'])})",
        "",
        "## Cross-Validation (Out-of-Fold)",
        f"- **4-class Accuracy**: **{cv['fourClass']['accuracyPct']}%** (Wilson95={cv['fourClass']['wilson95']}), Macro-F1=**{cv['fourClass']['macroF1']}**",
        f"- **Binary Accuracy**: **{cv['binary']['accuracyPct']}%** (Wilson95={cv['binary']['wilson95']}), Macro-F1=**{cv['binary']['macroF1']}**, MCC=**{cv['binary']['mcc']}**, ROC-AUC=**{cv['binary']['rocAuc']}**",
        f"- **Spearman rho**: **{cv['spearmanRho']}**",
    ]
    if ho:
        lines.extend(
            [
                "",
                "## Locked Holdout Evaluation (Zero Leakage)",
                f"- **4-class Accuracy**: **{ho['fourClass']['accuracyPct']}%** (Wilson95={ho['fourClass']['wilson95']}), Macro-F1=**{ho['fourClass']['macroF1']}**",
                f"- **Binary Accuracy**: **{ho['binary']['accuracyPct']}%** (Wilson95={ho['binary']['wilson95']}), Macro-F1=**{ho['binary']['macroF1']}**, MCC=**{ho['binary']['mcc']}**, ROC-AUC=**{ho['binary']['rocAuc']}**",
                f"- **Spearman rho**: **{ho['spearmanRho']}**",
            ]
        )
    path.write_text("\n".join(lines) + "\n", encoding="utf-8")


def run_physics_training(
    repo_root: Path,
    train_path: Path,
    holdout_path: Path,
    output_dir: Path,
    cv_folds: int = 5,
    cv_strategy: str = "group_position",
    prior_reg: float = 0.12,
    max_iter: int = 20,
    popsize: int = 8,
    seed: int = 42,
    eval_holdout: bool = False,
) -> Dict[str, object]:
    """Run physics-guided parameter calibration with OOF CV and artifact export."""
    train_records = load_dataset(train_path, repo_root)
    holdout_records = load_dataset(holdout_path, repo_root)
    leakage = assert_no_holdout_leakage(train_records, holdout_records)

    splits = make_cv_splits(train_records, n_splits=cv_folds, strategy=cv_strategy, seed=seed)
    oof_preds = [""] * len(train_records)
    oof_scores = [0.0] * len(train_records)
    oof_folds = [-1] * len(train_records)

    for fold_id, (tr_idx, va_idx) in enumerate(splits):
        tr_sub = [train_records[i] for i in tr_idx]
        va_sub = [train_records[i] for i in va_idx]
        cal = BiophysicalCalibrator(
            CalibrationConfig(
                prior_reg=prior_reg,
                seed=seed + fold_id,
                max_iter=max_iter,
                popsize=popsize,
                polish=False,
            )
        )
        fold_params, _ = cal.fit(tr_sub)
        vp, vs, _ = predict_with_params(va_sub, fold_params)
        for idx, pred, sc in zip(va_idx, vp, vs):
            oof_preds[idx] = pred
            oof_scores[idx] = sc
            oof_folds[idx] = fold_id

    cv_metrics = evaluate_predictions(train_records, oof_preds, oof_scores)

    # Full-dev fit for exported params.json.
    full_cal = BiophysicalCalibrator(
        CalibrationConfig(
            prior_reg=prior_reg,
            seed=seed,
            max_iter=max_iter,
            popsize=popsize,
            polish=True,
        )
    )
    final_params, fit_info = full_cal.fit(train_records)

    output_dir.mkdir(parents=True, exist_ok=True)
    params_file = output_dir / "params.json"
    final_params.save(params_file)
    _write_predictions_csv(output_dir / "cv_predictions.csv", train_records, oof_preds, oof_scores, oof_folds)

    holdout_metrics = None
    if eval_holdout:
        hp, hs, _ = predict_with_params(holdout_records, final_params)
        holdout_metrics = evaluate_predictions(holdout_records, hp, hs)
        _write_predictions_csv(output_dir / "holdout_predictions.csv", holdout_records, hp, hs)

    summary = {
        "mode": "physics_calibration",
        "timestampUtc": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "gitCommit": _git_head(repo_root),
        "trainDataset": str(train_path),
        "trainDatasetSha256": dataset_sha256(train_path),
        "holdoutDatasetSha256": dataset_sha256(holdout_path),
        "trainCount": len(train_records),
        "cvStrategy": cv_strategy,
        "cvFolds": len(splits),
        "leakageAudit": leakage,
        "fitInfo": fit_info,
        "cvMetrics": cv_metrics,
        "holdoutMetrics": holdout_metrics,
        "artifacts": {
            "paramsJson": str(params_file),
            "paramsSha256": _file_sha256(params_file),
        },
    }
    (output_dir / "metrics.json").write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    _write_markdown_report(output_dir / "training_report.md", "RA3·MolStudio Physics Calibration Report", summary)
    return summary


def run_ml_training(
    repo_root: Path,
    train_path: Path,
    holdout_path: Path,
    output_dir: Path,
    architecture: str = "linear_softmax",
    hidden_dim: int = 12,
    l2: float = 0.5,
    max_iter: int = 300,
    cv_folds: int = 5,
    cv_strategy: str = "group_position",
    seed: int = 42,
    model_name: str = "zmra3_ml_v1",
    eval_holdout: bool = False,
) -> Dict[str, object]:
    """Train LinearSoftmax or 2-layer MLP with OOF CV and export Go-ready model_weights.json."""
    train_records = load_dataset(train_path, repo_root)
    holdout_records = load_dataset(holdout_path, repo_root)
    leakage = assert_no_holdout_leakage(train_records, holdout_records)

    X_all, y_all, _ = records_to_xy(train_records)
    splits = make_cv_splits(train_records, n_splits=cv_folds, strategy=cv_strategy, seed=seed)

    def _build_model(fold_seed: int) -> BaseLearnedClassifier:
        if architecture == "linear_softmax":
            return LinearSoftmaxClassifier(l2=l2, max_iter=max_iter, model_name=model_name)
        if architecture == "mlp_relu":
            return MLPClassifier(hidden_dim=hidden_dim, l2=l2, max_iter=max_iter, seed=fold_seed, model_name=model_name)
        raise ValueError(f"unsupported architecture: {architecture}")

    oof_preds = [""] * len(train_records)
    oof_scores = [0.0] * len(train_records)
    oof_folds = [-1] * len(train_records)

    for fold_id, (tr_idx, va_idx) in enumerate(splits):
        clf = _build_model(seed + fold_id)
        clf.fit(X_all[tr_idx], y_all[tr_idx])
        vp, vs, _ = clf.predict(X_all[va_idx])
        for idx, pred, sc in zip(va_idx, vp, vs):
            oof_preds[idx] = pred
            oof_scores[idx] = sc
            oof_folds[idx] = fold_id

    cv_metrics = evaluate_predictions(train_records, oof_preds, oof_scores)

    final_clf = _build_model(seed)
    final_clf.fit(X_all, y_all)
    tr_preds, tr_scores, _ = final_clf.predict(X_all)
    train_metrics = evaluate_predictions(train_records, tr_preds, tr_scores)

    output_dir.mkdir(parents=True, exist_ok=True)
    weights_file = output_dir / "model_weights.json"
    final_clf.save(weights_file)
    _write_predictions_csv(output_dir / "cv_predictions.csv", train_records, oof_preds, oof_scores, oof_folds)

    holdout_metrics = None
    if eval_holdout:
        X_ho, _, _ = records_to_xy(holdout_records)
        hp, hs, _ = final_clf.predict(X_ho)
        holdout_metrics = evaluate_predictions(holdout_records, hp, hs)
        _write_predictions_csv(output_dir / "holdout_predictions.csv", holdout_records, hp, hs)

    summary = {
        "mode": "ml_training",
        "architecture": architecture,
        "hyperparams": {"hiddenDim": hidden_dim, "l2": l2, "maxIter": max_iter, "seed": seed},
        "timestampUtc": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "gitCommit": _git_head(repo_root),
        "trainDataset": str(train_path),
        "trainDatasetSha256": dataset_sha256(train_path),
        "holdoutDatasetSha256": dataset_sha256(holdout_path),
        "trainCount": len(train_records),
        "cvStrategy": cv_strategy,
        "cvFolds": len(splits),
        "leakageAudit": leakage,
        "trainMetrics": train_metrics,
        "cvMetrics": cv_metrics,
        "holdoutMetrics": holdout_metrics,
        "artifacts": {
            "weightsJson": str(weights_file),
            "weightsSha256": _file_sha256(weights_file),
        },
    }
    (output_dir / "metrics.json").write_text(json.dumps(summary, indent=2) + "\n", encoding="utf-8")
    _write_markdown_report(output_dir / "training_report.md", f"RA3·MolStudio ML Training Report ({architecture})", summary)
    return summary


def verify_go_parity(repo_root: Path) -> Dict[str, object]:
    """Verify exact numerical parity between Python physics.py and Go decision_vectors.json."""
    vec_path = repo_root / "services/mol-core-go/testdata/decision_vectors.json"
    doc = json.loads(vec_path.read_text(encoding="utf-8"))
    checked = 0
    mismatches: List[str] = []
    scalar_fields = [
        "blosum62", "granthamDist", "ddgKcalMol", "ddgUncertainty", "mjContactDdg",
        "packingSubScore", "physChemSubScore", "evoSubScore", "consensusAgreement",
        "foldDestabRisk", "catalyticDisruptProb", "moonlightingRetain", "decoupleOpportunity",
    ]
    for v in doc["vectors"]:
        if v.get("expectedError"):
            continue
        inp = v["input"]
        exp = v["expected"]
        got = evaluate_mutation(
            mutation=inp["mutation"],
            burial_cn10=int(inp["burialCn10"]),
            pocket_dist_ang=float(inp["pocketDistAng"]),
            conservation=float(inp["conservation"]),
            in_idr=bool(inp["inIdr"]),
            in_nls=bool(inp["inNls"]),
            plddt=float(inp["plddt"]) if inp.get("plddt") else None,
        )
        checked += 1
        if got["classCode"] != exp["classCode"]:
            mismatches.append(f"{v['id']}: classCode got={got['classCode']} want={exp['classCode']}")
        for f in scalar_fields:
            if abs(float(got[f]) - float(exp[f])) > 1e-6:
                mismatches.append(f"{v['id']}.{f}: got={got[f]} want={exp[f]}")
        for bf in ("helixPropensityDdg", "asymmetricVolDdg", "subSeverity", "catalyticChemMod"):
            if abs(float(got["biophysical"][bf]) - float(exp["biophysical"][bf])) > 1e-6:
                mismatches.append(f"{v['id']}.biophysical.{bf}: got={got['biophysical'][bf]} want={exp['biophysical'][bf]}")
    return {"checked": checked, "mismatches": mismatches, "pass": len(mismatches) == 0}
