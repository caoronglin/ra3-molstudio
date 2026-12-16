#!/usr/bin/env python3
"""RA3·MolStudio Decision Model Training, Calibration & Evaluation CLI.

Subcommands:
  verify-parity  Check bit-for-bit Python vs Go parity on decision_vectors.json
  check-leakage  Audit mutation and position overlap between train and holdout
  train-physics  Calibrate interpretable biophysical ModelParams with OOF CV
  train-ml       Train Linear Softmax / 2-layer MLP and export Go model_weights.json
  evaluate       Evaluate default physics, calibrated params.json, or model_weights.json
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO_ROOT / "training"))

from ra3_train.calibrator import predict_with_params
from ra3_train.dataset import assert_no_holdout_leakage, load_dataset, records_to_xy
from ra3_train.metrics import evaluate_predictions
from ra3_train.ml_models import load_learned_model
from ra3_train.physics import ModelParams
from ra3_train.pipeline import run_ml_training, run_physics_training, verify_go_parity


def _load_config(path: str | None) -> dict:
    if not path:
        return {}
    return json.loads(Path(path).read_text(encoding="utf-8"))


def cmd_verify_parity(_args: argparse.Namespace) -> int:
    res = verify_go_parity(REPO_ROOT)
    print(json.dumps(res, indent=2, ensure_ascii=False))
    return 0 if res["pass"] else 1


def cmd_check_leakage(args: argparse.Namespace) -> int:
    tr = load_dataset(Path(args.train), REPO_ROOT)
    ho = load_dataset(Path(args.holdout), REPO_ROOT)
    res = assert_no_holdout_leakage(tr, ho, strict_position=args.strict_position)
    print(json.dumps(res, indent=2, ensure_ascii=False))
    return 0


def cmd_train_physics(args: argparse.Namespace) -> int:
    cfg = _load_config(args.config)
    summary = run_physics_training(
        repo_root=REPO_ROOT,
        train_path=Path(args.train or cfg.get("train", REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json")),
        holdout_path=Path(args.holdout or cfg.get("holdout", REPO_ROOT / "datasets/zmra3_holdout_v1.json")),
        output_dir=Path(args.output_dir or cfg.get("outputDir", REPO_ROOT / "training/runs/physics_default")),
        cv_folds=int(args.cv_folds or cfg.get("cvFolds", 5)),
        cv_strategy=str(args.cv_strategy or cfg.get("cvStrategy", "group_position")),
        prior_reg=float(args.prior_reg if args.prior_reg is not None else cfg.get("priorReg", 0.12)),
        max_iter=int(args.max_iter or cfg.get("maxIter", 20)),
        popsize=int(args.popsize or cfg.get("popsize", 8)),
        seed=int(args.seed if args.seed is not None else cfg.get("seed", 42)),
        eval_holdout=bool(args.eval_holdout),
    )
    print(json.dumps(summary, indent=2, ensure_ascii=False))
    return 0


def cmd_train_ml(args: argparse.Namespace) -> int:
    cfg = _load_config(args.config)
    summary = run_ml_training(
        repo_root=REPO_ROOT,
        train_path=Path(args.train or cfg.get("train", REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json")),
        holdout_path=Path(args.holdout or cfg.get("holdout", REPO_ROOT / "datasets/zmra3_holdout_v1.json")),
        output_dir=Path(args.output_dir or cfg.get("outputDir", REPO_ROOT / "training/runs/ml_default")),
        architecture=str(args.arch or cfg.get("architecture", "linear_softmax")),
        hidden_dim=int(args.hidden_dim or cfg.get("hiddenDim", 12)),
        l2=float(args.l2 if args.l2 is not None else cfg.get("l2", 0.5)),
        max_iter=int(args.max_iter or cfg.get("maxIter", 300)),
        cv_folds=int(args.cv_folds or cfg.get("cvFolds", 5)),
        cv_strategy=str(args.cv_strategy or cfg.get("cvStrategy", "group_position")),
        seed=int(args.seed if args.seed is not None else cfg.get("seed", 42)),
        model_name=str(args.model_name or cfg.get("modelName", "zmra3_ml_v1")),
        eval_holdout=bool(args.eval_holdout),
    )
    print(json.dumps(summary, indent=2, ensure_ascii=False))
    return 0


def cmd_evaluate(args: argparse.Namespace) -> int:
    records = load_dataset(Path(args.dataset), REPO_ROOT)
    if args.weights:
        clf = load_learned_model(Path(args.weights))
        X, _, _ = records_to_xy(records)
        preds, scores, _ = clf.predict(X)
        label = f"learned:{clf.model_name} ({clf.architecture})"
    elif args.params:
        params = ModelParams.load(Path(args.params))
        preds, scores, _ = predict_with_params(records, params)
        label = f"physics:{params.version}"
    else:
        params = ModelParams()
        preds, scores, _ = predict_with_params(records, params)
        label = f"physics:{params.version} (default)"
    res = {"model": label, "dataset": str(args.dataset), "metrics": evaluate_predictions(records, preds, scores)}
    print(json.dumps(res, indent=2, ensure_ascii=False))
    return 0


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description="RA3·MolStudio Decision Model Training Framework CLI")
    sub = p.add_subparsers(dest="command", required=True)

    sp = sub.add_parser("verify-parity", help="Verify exact Python vs Go numerical parity")
    sp.set_defaults(func=cmd_verify_parity)

    sp = sub.add_parser("check-leakage", help="Check train/holdout leakage")
    sp.add_argument("--train", default=str(REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json"))
    sp.add_argument("--holdout", default=str(REPO_ROOT / "datasets/zmra3_holdout_v1.json"))
    sp.add_argument("--strict-position", action="store_true")
    sp.set_defaults(func=cmd_check_leakage)

    sp = sub.add_parser("train-physics", help="Calibrate biophysical ModelParams with OOF CV")
    sp.add_argument("--config", help="Optional JSON config file")
    sp.add_argument("--train", help="Training dataset JSON/CSV")
    sp.add_argument("--holdout", help="Locked holdout dataset JSON")
    sp.add_argument("--output-dir", help="Artifact output directory")
    sp.add_argument("--cv-folds", type=int)
    sp.add_argument("--cv-strategy", choices=["group_position", "stratified"])
    sp.add_argument("--prior-reg", type=float)
    sp.add_argument("--max-iter", type=int)
    sp.add_argument("--popsize", type=int)
    sp.add_argument("--seed", type=int)
    sp.add_argument("--eval-holdout", action="store_true", help="Evaluate final fitted model on locked holdout")
    sp.set_defaults(func=cmd_train_physics)

    sp = sub.add_parser("train-ml", help="Train Linear Softmax / 2-layer MLP classifier")
    sp.add_argument("--config", help="Optional JSON config file")
    sp.add_argument("--train", help="Training dataset JSON/CSV")
    sp.add_argument("--holdout", help="Locked holdout dataset JSON")
    sp.add_argument("--output-dir", help="Artifact output directory")
    sp.add_argument("--arch", choices=["linear_softmax", "mlp_relu"])
    sp.add_argument("--hidden-dim", type=int)
    sp.add_argument("--l2", type=float)
    sp.add_argument("--max-iter", type=int)
    sp.add_argument("--cv-folds", type=int)
    sp.add_argument("--cv-strategy", choices=["group_position", "stratified"])
    sp.add_argument("--seed", type=int)
    sp.add_argument("--model-name")
    sp.add_argument("--eval-holdout", action="store_true", help="Evaluate final fitted model on locked holdout")
    sp.set_defaults(func=cmd_train_ml)

    sp = sub.add_parser("evaluate", help="Evaluate default physics, calibrated params, or learned weights")
    sp.add_argument("--dataset", default=str(REPO_ROOT / "datasets/zmra3_holdout_v1.json"))
    sp.add_argument("--params", help="Path to calibrated params.json")
    sp.add_argument("--weights", help="Path to trained model_weights.json")
    sp.set_defaults(func=cmd_evaluate)

    return p


def main() -> int:
    parser = build_parser()
    args = parser.parse_args()
    return args.func(args)


if __name__ == "__main__":
    raise SystemExit(main())
