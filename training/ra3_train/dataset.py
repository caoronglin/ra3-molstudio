"""Dataset ingestion, ZmRA3 structural enrichment, anti-leakage guards,
and position-grouped cross-validation splitters.
"""

from __future__ import annotations

import csv
import hashlib
import json
import re
from dataclasses import dataclass
from pathlib import Path
from typing import Dict, Iterable, List, Optional, Sequence, Tuple

import numpy as np

from .physics import CLASSES, DISRUPTIVE_CLASSES, extract_feature_vector, parse_mutation_code


class LeakageError(RuntimeError):
    """Raised when holdout records contaminate a training/calibration split."""


@dataclass
class SiteProfile:
    position: int
    aa: str
    plddt: float
    cn10: int
    pocket_dist_ang: float
    conservation: float


@dataclass
class MutationRecord:
    mutation: str
    position: int
    wild_type: str
    mutant: str
    expected_class: str
    expected_binary: int  # 1 = disruptive, 0 = neutral
    severity_tier: float
    cn10: int
    pocket_dist_ang: float
    conservation: float
    in_idr: bool
    in_nls: bool
    plddt: Optional[float] = None
    provenance: str = ""

    def feature_vector(self) -> List[float]:
        return extract_feature_vector(
            mutation=self.mutation,
            burial_cn10=self.cn10,
            pocket_dist_ang=self.pocket_dist_ang,
            conservation=self.conservation,
            in_idr=self.in_idr,
            in_nls=self.in_nls,
            plddt=self.plddt,
        )


_PROFILE_RE = re.compile(
    r"\{Position:\s*(\d+),\s*AA:\s*'([A-Z])',\s*CN10:\s*(\d+),\s*"
    r"PocketDistAng:\s*([0-9.]+),\s*PLDDT:\s*([0-9.]+),\s*Conservation:\s*([0-9.]+)\}"
)


def load_zmra3_profile(repo_root: Path | str) -> Dict[int, SiteProfile]:
    """Parse canonical per-residue descriptors directly from zmra3_data.go."""
    data_go = Path(repo_root) / "services/mol-core-go/internal/decision/zmra3_data.go"
    if not data_go.exists():
        return {}
    text = data_go.read_text(encoding="utf-8")
    out: Dict[int, SiteProfile] = {}
    for m in _PROFILE_RE.finditer(text):
        pos = int(m.group(1))
        out[pos] = SiteProfile(
            position=pos,
            aa=m.group(2),
            cn10=int(m.group(3)),
            pocket_dist_ang=float(m.group(4)),
            plddt=float(m.group(5)),
            conservation=float(m.group(6)),
        )
    return out


def _binary_from_raw(rec: Dict[str, object], expected_class: str) -> int:
    raw_bin = rec.get("binaryLabel") or rec.get("expectedBinary")
    if isinstance(raw_bin, str):
        low = raw_bin.strip().lower()
        if low in ("disruptive", "1", "true", "positive"):
            return 1
        if low in ("neutral", "0", "false", "negative"):
            return 0
    if isinstance(raw_bin, (int, float)):
        return 1 if raw_bin > 0 else 0
    return 1 if expected_class in DISRUPTIVE_CLASSES else 0


def _enrich_record(
    raw: Dict[str, object],
    profile: Dict[int, SiteProfile],
) -> MutationRecord:
    mut = str(raw["mutation"]).strip().upper()
    wt, pos, mt = parse_mutation_code(mut)
    site = profile.get(pos)

    cn10 = int(raw["cn10"]) if raw.get("cn10") not in (None, "") else (
        int(raw["burialCn10"]) if raw.get("burialCn10") not in (None, "") else (site.cn10 if site else 12)
    )
    pdist = float(raw["pocketDistAng"]) if raw.get("pocketDistAng") not in (None, "") else (
        site.pocket_dist_ang if site else 15.0
    )
    cons = float(raw["conservation"]) if raw.get("conservation") not in (None, "") else (
        site.conservation if site else 0.7
    )
    plddt_raw = raw.get("plddt")
    plddt = float(plddt_raw) if plddt_raw not in (None, "") else (site.plddt if site else None)
    in_idr = bool(raw["inIdr"]) if "inIdr" in raw and raw["inIdr"] not in (None, "") else (pos <= 95)
    in_nls = bool(raw["inNls"]) if "inNls" in raw and raw["inNls"] not in (None, "") else (350 <= pos <= 356)

    exp_cls = str(raw.get("expectedClass", "Moderate_or_Neutral")).strip()
    if exp_cls not in CLASSES:
        # Support DMS score datasets by mapping numeric dms_score when class is absent.
        if "dms_score" in raw and raw["dms_score"] not in (None, ""):
            dms = float(raw["dms_score"])
            exp_cls = "Core_Destabilizing" if dms <= -1.5 else "Moderate_or_Neutral"
        else:
            raise ValueError(f"unsupported expectedClass {exp_cls!r} for {mut}")

    sev_raw = raw.get("severityTier")
    if sev_raw not in (None, ""):
        sev = float(sev_raw)
    elif "dms_score" in raw and raw["dms_score"] not in (None, ""):
        sev = -float(raw["dms_score"])
    else:
        sev = {"Core_Destabilizing": 3.0, "Catalytic_Uncoupled": 2.0, "Moderate_or_Neutral": 1.0, "Decoupled_Editing_Target": 0.0}[exp_cls]

    return MutationRecord(
        mutation=mut,
        position=pos,
        wild_type=wt,
        mutant=mt,
        expected_class=exp_cls,
        expected_binary=_binary_from_raw(raw, exp_cls),
        severity_tier=sev,
        cn10=cn10,
        pocket_dist_ang=pdist,
        conservation=cons,
        in_idr=in_idr,
        in_nls=in_nls,
        plddt=plddt,
        provenance=str(raw.get("provenance", "")),
    )


def load_dataset(
    path: Path | str,
    repo_root: Optional[Path | str] = None,
) -> List[MutationRecord]:
    """Load mutation dataset from MolStudio JSON or CSV/DMS table."""
    p = Path(path)
    root = Path(repo_root) if repo_root else p.resolve().parents[1]
    profile = load_zmra3_profile(root)

    if p.suffix.lower() == ".json":
        doc = json.loads(p.read_text(encoding="utf-8"))
        rows = doc["records"] if isinstance(doc, dict) and "records" in doc else doc
        return [_enrich_record(r, profile) for r in rows]

    if p.suffix.lower() == ".csv":
        records: List[MutationRecord] = []
        with p.open("r", encoding="utf-8", newline="") as fh:
            reader = csv.DictReader(fh)
            for row in reader:
                records.append(_enrich_record(row, profile))
        return records

    raise ValueError(f"unsupported dataset extension: {p.suffix}")


def dataset_sha256(path: Path | str) -> str:
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def assert_no_holdout_leakage(
    train_records: Sequence[MutationRecord],
    holdout_records: Sequence[MutationRecord],
    strict_position: bool = False,
) -> Dict[str, object]:
    """Enforce zero mutation overlap between train and holdout sets."""
    train_muts = {r.mutation for r in train_records}
    hold_muts = {r.mutation for r in holdout_records}
    mut_overlap = sorted(train_muts & hold_muts)

    train_pos = {r.position for r in train_records}
    hold_pos = {r.position for r in holdout_records}
    pos_overlap = sorted(train_pos & hold_pos)

    if mut_overlap:
        raise LeakageError(
            f"HOLDOUT LEAKAGE DETECTED: {len(mut_overlap)} shared mutation(s): {mut_overlap[:10]}"
        )
    if strict_position and pos_overlap:
        raise LeakageError(
            f"STRICT POSITION LEAKAGE DETECTED: {len(pos_overlap)} shared residue position(s): {pos_overlap[:10]}"
        )
    return {
        "trainCount": len(train_records),
        "holdoutCount": len(holdout_records),
        "mutationOverlap": mut_overlap,
        "positionOverlap": pos_overlap,
        "status": "PASS",
    }


def make_cv_splits(
    records: Sequence[MutationRecord],
    n_splits: int = 5,
    strategy: str = "group_position",
    seed: int = 42,
) -> List[Tuple[List[int], List[int]]]:
    """Build deterministic CV folds.

    - `group_position`: keeps all mutations at the same residue position in the
      same fold (prevents site-level leakage in protein mutation ML).
    - `stratified`: balances 4-class proportions across folds.
    """
    n = len(records)
    if n < 2:
        raise ValueError("need at least 2 records for cross-validation")
    k = max(2, min(n_splits, n))
    rng = np.random.default_rng(seed)

    if strategy == "group_position":
        by_pos: Dict[int, List[int]] = {}
        for idx, rec in enumerate(records):
            by_pos.setdefault(rec.position, []).append(idx)
        groups = list(by_pos.items())
        rng.shuffle(groups)
        # Sort descending by group size for balanced fold allocation.
        groups.sort(key=lambda kv: len(kv[1]), reverse=True)
        k = min(k, len(groups))
        fold_bins: List[List[int]] = [[] for _ in range(k)]
        for _, idxs in groups:
            target = min(range(k), key=lambda f: len(fold_bins[f]))
            fold_bins[target].extend(idxs)
    elif strategy == "stratified":
        by_cls: Dict[str, List[int]] = {}
        for idx, rec in enumerate(records):
            by_cls.setdefault(rec.expected_class, []).append(idx)
        fold_bins = [[] for _ in range(k)]
        for cls in sorted(by_cls.keys()):
            idxs = list(by_cls[cls])
            rng.shuffle(idxs)
            for i, idx in enumerate(idxs):
                fold_bins[i % k].append(idx)
    else:
        raise ValueError(f"unsupported CV strategy: {strategy}")

    splits: List[Tuple[List[int], List[int]]] = []
    all_idx = set(range(n))
    for val_idx in fold_bins:
        val_sorted = sorted(val_idx)
        train_sorted = sorted(all_idx - set(val_sorted))
        if val_sorted and train_sorted:
            splits.append((train_sorted, val_sorted))
    return splits


def records_to_xy(records: Sequence[MutationRecord]) -> Tuple[np.ndarray, np.ndarray, np.ndarray]:
    """Convert records into feature matrix X [N, 16], 4-class y [N], binary y_bin [N]."""
    cls_to_idx = {c: i for i, c in enumerate(CLASSES)}
    X = np.asarray([r.feature_vector() for r in records], dtype=np.float64)
    y = np.asarray([cls_to_idx[r.expected_class] for r in records], dtype=np.int64)
    y_bin = np.asarray([r.expected_binary for r in records], dtype=np.int64)
    return X, y, y_bin
