"""Unit and integration tests for the RA3·MolStudio decision model training framework."""

from __future__ import annotations

import json
import sys
import tempfile
import unittest
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO_ROOT / "training"))

from ra3_train.calibrator import BiophysicalCalibrator, CalibrationConfig
from ra3_train.dataset import (
    LeakageError,
    assert_no_holdout_leakage,
    load_dataset,
    make_cv_splits,
    records_to_xy,
)
from ra3_train.ml_models import LinearSoftmaxClassifier, MLPClassifier, load_learned_model
from ra3_train.physics import CANONICAL_FEATURE_NAMES, ModelParams
from ra3_train.pipeline import run_ml_training, run_physics_training, verify_go_parity


class TestTrainingFramework(unittest.TestCase):
    def test_exact_python_go_parity(self) -> None:
        res = verify_go_parity(REPO_ROOT)
        self.assertTrue(res["pass"], f"Python/Go parity mismatches: {res['mismatches'][:5]}")
        self.assertGreaterEqual(res["checked"], 95)

    def test_leakage_guard_passes_dev30_and_catches_contamination(self) -> None:
        dev = load_dataset(REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json", REPO_ROOT)
        ho = load_dataset(REPO_ROOT / "datasets/zmra3_holdout_v1.json", REPO_ROOT)
        audit = assert_no_holdout_leakage(dev, ho)
        self.assertEqual(audit["status"], "PASS")
        self.assertEqual(audit["mutationOverlap"], [])

        contaminated = list(dev) + [ho[0]]
        with self.assertRaises(LeakageError):
            assert_no_holdout_leakage(contaminated, ho)

    def test_position_grouped_cv_has_zero_site_overlap(self) -> None:
        dev = load_dataset(REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json", REPO_ROOT)
        splits = make_cv_splits(dev, n_splits=5, strategy="group_position", seed=42)
        self.assertEqual(len(splits), 5)
        for tr_idx, va_idx in splits:
            tr_pos = {dev[i].position for i in tr_idx}
            va_pos = {dev[i].position for i in va_idx}
            self.assertEqual(tr_pos & va_pos, set())

    def test_physics_calibration_end_to_end(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            out_dir = Path(tmp) / "phys"
            summary = run_physics_training(
                repo_root=REPO_ROOT,
                train_path=REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json",
                holdout_path=REPO_ROOT / "datasets/zmra3_holdout_v1.json",
                output_dir=out_dir,
                cv_folds=3,
                max_iter=5,
                popsize=4,
                eval_holdout=True,
            )
            self.assertTrue((out_dir / "params.json").exists())
            self.assertTrue((out_dir / "metrics.json").exists())
            self.assertTrue((out_dir / "training_report.md").exists())
            loaded = ModelParams.load(out_dir / "params.json")
            loaded.validate()
            self.assertGreaterEqual(summary["cvMetrics"]["fourClass"]["accuracyPct"], 85.0)
            self.assertGreaterEqual(summary["holdoutMetrics"]["binary"]["accuracyPct"], 80.0)

    def test_linear_and_mlp_training_and_artifact_schema(self) -> None:
        dev = load_dataset(REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json", REPO_ROOT)
        X, y, _ = records_to_xy(dev)
        self.assertEqual(X.shape[1], len(CANONICAL_FEATURE_NAMES))

        for arch in ("linear_softmax", "mlp_relu"):
            with tempfile.TemporaryDirectory() as tmp:
                out_dir = Path(tmp) / arch
                summary = run_ml_training(
                    repo_root=REPO_ROOT,
                    train_path=REPO_ROOT / "datasets/zmra3_mutation_benchmark_dev30.json",
                    holdout_path=REPO_ROOT / "datasets/zmra3_holdout_v1.json",
                    output_dir=out_dir,
                    architecture=arch,
                    hidden_dim=8,
                    l2=0.4,
                    max_iter=150,
                    cv_folds=5,
                    eval_holdout=True,
                )
                wpath = out_dir / "model_weights.json"
                self.assertTrue(wpath.exists())
                art = json.loads(wpath.read_text(encoding="utf-8"))
                self.assertEqual(art["architecture"], arch)
                self.assertEqual(art["featureNames"], CANONICAL_FEATURE_NAMES)

                reloaded = load_learned_model(wpath)
                preds, scores, probs = reloaded.predict(X)
                self.assertEqual(len(preds), len(dev))
                self.assertEqual(probs.shape, (len(dev), 4))
                self.assertGreaterEqual(summary["trainMetrics"]["fourClass"]["accuracyPct"], 90.0)


if __name__ == "__main__":
    unittest.main()
