#!/usr/bin/env python3
"""Local ONNX Runtime ESM-2 masked-marginal scorer for RA3·MolStudio.

Reads a single JSON request on stdin:
    {"mutation": "D110E", "sequence": "M...", "model": "esm2_t6_8M_UR50D"}
Writes a single JSON ExternalScore on stdout:
    {"provider": "onnx:esm2_t6_8M_UR50D", "logOdds": -6.12, "disruptProb": 91.3}

Requires: pip install onnxruntime numpy
"""

import argparse
import json
import math
import sys

# Standard Fairseq / HuggingFace ESM-2 token vocabulary indices.
ESM2_VOCAB = {
    "<cls>": 0, "<pad>": 1, "<eos>": 2, "<unk>": 3,
    "L": 4, "A": 5, "G": 6, "V": 7, "S": 8, "E": 9, "R": 10, "T": 11,
    "I": 12, "D": 13, "P": 14, "K": 15, "Q": 16, "N": 17, "F": 18,
    "Y": 19, "M": 20, "H": 21, "W": 22, "C": 23, "<mask>": 32,
}


def log_softmax(logits):
    m = max(logits)
    exps = [math.exp(x - m) for x in logits]
    s = math.log(sum(exps))
    return [x - m - s for x in logits]


def score_onnx(model_path: str, sequence: str, mutation: str, model_label: str):
    try:
        import numpy as np
        import onnxruntime as ort
    except ImportError as exc:
        raise RuntimeError(
            "onnxruntime and numpy are required: pip install onnxruntime numpy"
        ) from exc

    mut = mutation.strip().upper()
    wt, mt = mut[0], mut[-1]
    pos = int(mut[1:-1])
    if pos < 1 or pos > len(sequence):
        raise ValueError(f"position {pos} out of range for sequence length {len(sequence)}")
    if wt not in ESM2_VOCAB or mt not in ESM2_VOCAB:
        raise ValueError(f"unsupported amino acid in mutation {mut}")

    tokens = [ESM2_VOCAB["<cls>"]] + [
        ESM2_VOCAB.get(ch, ESM2_VOCAB["<unk>"]) for ch in sequence.upper()
    ] + [ESM2_VOCAB["<eos>"]]
    # Masked marginal: mask the mutated residue index (1-based matches <cls>-shifted index).
    tokens[pos] = ESM2_VOCAB["<mask>"]

    input_ids = np.array([tokens], dtype=np.int64)
    attention_mask = np.ones_like(input_ids, dtype=np.int64)

    sess = ort.InferenceSession(model_path, providers=["CPUExecutionProvider"])
    input_names = {inp.name for inp in sess.get_inputs()}
    feeds = {"input_ids": input_ids}
    if "attention_mask" in input_names:
        feeds["attention_mask"] = attention_mask

    logits = sess.run(None, feeds)[0][0][pos].tolist()
    lprobs = log_softmax(logits)
    log_odds = float(lprobs[ESM2_VOCAB[mt]] - lprobs[ESM2_VOCAB[wt]])
    disrupt_prob = round(100.0 / (1.0 + math.exp(0.65 * (log_odds + 2.5))), 1)
    return {
        "provider": f"onnx:{model_label or 'esm2'}",
        "logOdds": round(log_odds, 4),
        "disruptProb": disrupt_prob,
    }


def main():
    parser = argparse.ArgumentParser(description="Local ONNX ESM-2 scorer for MolStudio")
    parser.add_argument("--model", required=True, help="Path to exported ESM-2 .onnx model")
    args = parser.parse_args()

    req = json.loads(sys.stdin.read())
    res = score_onnx(
        args.model,
        req["sequence"],
        req["mutation"],
        req.get("model", "esm2_t6_8M_UR50D"),
    )
    sys.stdout.write(json.dumps(res) + "\n")


if __name__ == "__main__":
    main()
