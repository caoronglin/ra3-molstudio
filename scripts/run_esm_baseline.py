#!/usr/bin/env python3
"""Optional external zero-shot predictor for the holdout baseline.

This is a RESEARCH/REGENERATION script, not a production runtime dependency and
not used by `make verify` (the resulting JSON fixture is committed). It uses an
ESM-2 masked language model to compute, at each mutated position:

    score = log P(mutant | sequence with position masked)
            - log P(wild-type | sequence with position masked)

Negative scores mean the mutant is less likely than WT under the model; the
predeclared binary rule is disruptive iff score < 0. No threshold is tuned on
holdout labels.

Example (public model; HF_ENDPOINT may be omitted on a normal network):
    HF_ENDPOINT=https://hf-mirror.com python3 scripts/run_esm_baseline.py
"""
from __future__ import annotations

import argparse
import csv
import hashlib
import json
from datetime import datetime, timezone
from pathlib import Path

import torch
from scipy.stats import spearmanr
from transformers import AutoModelForMaskedLM, AutoTokenizer


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--model", default="facebook/esm2_t6_8M_UR50D")
    ap.add_argument("--dataset", default="datasets/zmra3_holdout_v1.json")
    ap.add_argument("--output", default="datasets/zmra3_holdout_esm2_scores.json")
    ap.add_argument("--evidence", default="evidence/esm2_baseline.json")
    args = ap.parse_args()

    ds = json.loads(Path(args.dataset).read_text())
    seq = ds["referenceSequence"]
    records = ds["records"]
    positions = sorted({r["position"] for r in records})

    tokenizer = AutoTokenizer.from_pretrained(args.model)
    model = AutoModelForMaskedLM.from_pretrained(args.model)
    model.eval()
    torch.set_num_threads(4)
    revision = getattr(model.config, "_commit_hash", None) or "unknown"

    encoded = tokenizer(seq, return_tensors="pt")
    input_ids = encoded["input_ids"]
    if input_ids.shape[1] != len(seq) + 2:
        raise RuntimeError(f"unexpected ESM token length {input_ids.shape[1]} for {len(seq)} aa")

    logprob_by_pos: dict[int, torch.Tensor] = {}
    with torch.no_grad():
        for pos in positions:
            masked = input_ids.clone()
            # ESM adds CLS at token index 0, so residue pos is token index pos.
            masked[0, pos] = tokenizer.mask_token_id
            logits = model(input_ids=masked).logits[0, pos]
            logprob_by_pos[pos] = torch.log_softmax(logits, dim=-1)

    scores: dict[str, float] = {}
    rows = []
    for r in records:
        pos = r["position"]
        wt, mt = r["wildType"], r["mutant"]
        wt_id = tokenizer.convert_tokens_to_ids(wt)
        mt_id = tokenizer.convert_tokens_to_ids(mt)
        lp = logprob_by_pos[pos]
        score = float((lp[mt_id] - lp[wt_id]).item())
        scores[r["mutation"]] = round(score, 6)
        rows.append({
            "mutation": r["mutation"],
            "position": pos,
            "score": round(score, 6),
            "severityTier": r["severityTier"],
            "expectedBinary": r["binaryLabel"],
            "expectedClass": r["expectedClass"],
        })

    rho, pvalue = spearmanr([r["score"] for r in rows], [r["severityTier"] for r in rows])
    payload = {
        "model": args.model,
        "revision": revision,
        "sequenceSha256": hashlib.sha256(seq.encode()).hexdigest(),
        "scoreDefinition": "masked-marginal logP(mutant)-logP(wildType) at the mutated position",
        "disruptiveThreshold": 0.0,
        "thresholdRule": "disruptive iff score < 0; fixed before holdout evaluation",
        "generatedAt": datetime.now(timezone.utc).isoformat(),
        "n": len(scores),
        "scores": scores,
    }
    Path(args.output).write_text(json.dumps(payload, indent=2, ensure_ascii=False) + "\n")

    evidence = {
        "model": args.model,
        "revision": revision,
        "n": len(rows),
        "spearmanScoreVsSeverity": None if rho != rho else round(float(rho), 4),
        "spearmanPValue": None if pvalue != pvalue else float(pvalue),
        "note": "External zero-shot predictor; score threshold 0 was not tuned on holdout labels. Correlation is descriptive, not evidence of calibrated clinical/breeding utility.",
        "rows": rows,
    }
    Path(args.evidence).parent.mkdir(parents=True, exist_ok=True)
    Path(args.evidence).write_text(json.dumps(evidence, indent=2, ensure_ascii=False) + "\n")
    with Path("evidence/esm2_scores.csv").open("w", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)
    print(json.dumps({k: v for k, v in evidence.items() if k != "rows"}, indent=2))


if __name__ == "__main__":
    main()
