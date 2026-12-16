"""Scientific evaluation metrics matching MolStudio's Go benchmark suite
(4-class Accuracy/Macro-F1, Binary Accuracy/Macro-F1/MCC/ROC-AUC, Spearman rho,
Wilson 95% confidence intervals, and confusion matrices).
"""

from __future__ import annotations

import math
from typing import Dict, List, Optional, Sequence, Tuple

import numpy as np
from scipy.stats import spearmanr

from .dataset import MutationRecord
from .physics import CLASSES, DISRUPTIVE_CLASSES


def wilson_ci95(k: int, n: int) -> Tuple[float, float]:
    if n <= 0:
        return 0.0, 0.0
    z = 1.959963984540054
    p = k / n
    denom = 1.0 + z * z / n
    center = (p + z * z / (2.0 * n)) / denom
    half = (z * math.sqrt((p * (1.0 - p) + z * z / (4.0 * n)) / n)) / denom
    return round(max(0.0, center - half) * 100.0, 1), round(min(1.0, center + half) * 100.0, 1)


def roc_auc_score(y_true: Sequence[int], y_score: Sequence[float]) -> Optional[float]:
    yt = np.asarray(y_true, dtype=np.int64)
    ys = np.asarray(y_score, dtype=np.float64)
    pos = yt == 1
    neg = yt == 0
    n_pos = int(np.sum(pos))
    n_neg = int(np.sum(neg))
    if n_pos == 0 or n_neg == 0:
        return None
    # Mann-Whitney U statistic with tie handling.
    order = np.argsort(ys)
    ranks = np.empty_like(order, dtype=np.float64)
    sorted_s = ys[order]
    i = 0
    n = len(ys)
    while i < n:
        j = i
        while j + 1 < n and sorted_s[j + 1] == sorted_s[i]:
            j += 1
        avg_rank = 0.5 * (i + j) + 1.0
        for t in range(i, j + 1):
            ranks[order[t]] = avg_rank
        i = j + 1
    sum_pos_ranks = float(np.sum(ranks[pos]))
    auc = (sum_pos_ranks - n_pos * (n_pos + 1) / 2.0) / (n_pos * n_neg)
    return round(float(auc), 4)


def evaluate_predictions(
    records: Sequence[MutationRecord],
    pred_classes: Sequence[str],
    pred_scores: Sequence[float],
    pred_binary: Optional[Sequence[int]] = None,
) -> Dict[str, object]:
    """Compute comprehensive 4-class, binary, and rank-correlation metrics."""
    n = len(records)
    if n == 0:
        raise ValueError("cannot evaluate empty record list")

    true_cls = [r.expected_class for r in records]
    true_bin = [r.expected_binary for r in records]
    true_sev = [r.severity_tier for r in records]
    if pred_binary is None:
        pred_bin = [1 if c in DISRUPTIVE_CLASSES else 0 for c in pred_classes]
    else:
        pred_bin = [int(b) for b in pred_binary]

    correct_4 = sum(1 for a, b in zip(true_cls, pred_classes) if a == b)
    acc_4 = round((correct_4 / n) * 100.0, 1)
    ci4 = wilson_ci95(correct_4, n)

    per_class: Dict[str, Dict[str, object]] = {}
    f1s: List[float] = []
    cm = {c: {c2: 0 for c2 in CLASSES} for c in CLASSES}
    for yt, yp in zip(true_cls, pred_classes):
        if yt in cm and yp in cm[yt]:
            cm[yt][yp] += 1

    for c in CLASSES:
        tp = sum(1 for yt, yp in zip(true_cls, pred_classes) if yt == c and yp == c)
        fp = sum(1 for yt, yp in zip(true_cls, pred_classes) if yt != c and yp == c)
        fn = sum(1 for yt, yp in zip(true_cls, pred_classes) if yt == c and yp != c)
        support = tp + fn
        prec = tp / (tp + fp) if (tp + fp) > 0 else 0.0
        rec = tp / support if support > 0 else 0.0
        f1 = (2.0 * prec * rec / (prec + rec)) if (prec + rec) > 0 else 0.0
        if support > 0:
            f1s.append(f1)
        per_class[c] = {
            "support": support,
            "tp": tp,
            "fp": fp,
            "fn": fn,
            "precision": round(prec, 3),
            "recall": round(rec, 3),
            "f1": round(f1, 3),
        }
    macro_f1_4 = round(float(np.mean(f1s)) if f1s else 0.0, 3)

    tp_b = sum(1 for yt, yp in zip(true_bin, pred_bin) if yt == 1 and yp == 1)
    fp_b = sum(1 for yt, yp in zip(true_bin, pred_bin) if yt == 0 and yp == 1)
    tn_b = sum(1 for yt, yp in zip(true_bin, pred_bin) if yt == 0 and yp == 0)
    fn_b = sum(1 for yt, yp in zip(true_bin, pred_bin) if yt == 1 and yp == 0)
    acc_b = round(((tp_b + tn_b) / n) * 100.0, 1)
    ci_b = wilson_ci95(tp_b + tn_b, n)

    def _bin_f1(tp: int, fp: int, fn: int) -> float:
        p = tp / (tp + fp) if (tp + fp) > 0 else 0.0
        r = tp / (tp + fn) if (tp + fn) > 0 else 0.0
        return (2.0 * p * r / (p + r)) if (p + r) > 0 else 0.0

    macro_f1_b = round(0.5 * (_bin_f1(tp_b, fp_b, fn_b) + _bin_f1(tn_b, fn_b, fp_b)), 3)
    mcc_denom = math.sqrt(float((tp_b + fp_b) * (tp_b + fn_b) * (tn_b + fp_b) * (tn_b + fn_b)))
    mcc = round(((tp_b * tn_b - fp_b * fn_b) / mcc_denom) if mcc_denom > 0 else 0.0, 3)

    rho = 0.0
    if len(set(true_sev)) > 1 and len(set(pred_scores)) > 1:
        r_val = spearmanr(pred_scores, true_sev).statistic
        if not math.isnan(r_val):
            rho = round(float(r_val), 3)

    return {
        "n": n,
        "fourClass": {
            "accuracyPct": acc_4,
            "wilson95": list(ci4),
            "macroF1": macro_f1_4,
            "perClass": per_class,
            "confusionMatrix": cm,
        },
        "binary": {
            "accuracyPct": acc_b,
            "wilson95": list(ci_b),
            "macroF1": macro_f1_b,
            "mcc": mcc,
            "rocAuc": roc_auc_score(true_bin, pred_scores),
            "tp": tp_b,
            "fp": fp_b,
            "tn": tn_b,
            "fn": fn_b,
        },
        "spearmanRho": rho,
    }
