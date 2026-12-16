"""Pure NumPy + SciPy L-BFGS-B supervised mutation classifiers.

Implements:
- `LinearSoftmaxClassifier`: L2-regularized multinomial logistic regression.
- `MLPClassifier`: 2-layer ReLU neural network with exact analytical gradients.

Both serialize cleanly to `model_weights.json`, which is loaded natively by Go's
zero-CGO `decision.LoadLearnedScorer()` (`MOLSTUDIO_LEARNED_MODEL`).
"""

from __future__ import annotations

import json
from pathlib import Path
from typing import Dict, List, Optional, Sequence, Tuple

import numpy as np
from scipy.optimize import minimize

from .physics import CANONICAL_FEATURE_NAMES, CLASSES, DISRUPTIVE_CLASSES


def _softmax(logits: np.ndarray) -> np.ndarray:
    shifted = logits - np.max(logits, axis=1, keepdims=True)
    exps = np.exp(shifted)
    return exps / np.sum(exps, axis=1, keepdims=True)


def _class_sample_weights(y: np.ndarray, n_classes: int) -> np.ndarray:
    counts = np.bincount(y, minlength=n_classes).astype(np.float64)
    present = counts > 0
    n_present = max(1, int(np.sum(present)))
    w_cls = np.zeros(n_classes, dtype=np.float64)
    w_cls[present] = len(y) / (n_present * counts[present])
    weights = w_cls[y]
    return weights / np.sum(weights)


class BaseLearnedClassifier:
    architecture: str = ""
    model_name: str = ""

    def __init__(self, model_name: str = "zmra3_learned") -> None:
        self.model_name = model_name
        self.classes: List[str] = list(CLASSES)
        self.feature_names: List[str] = list(CANONICAL_FEATURE_NAMES)
        self.feature_mean: Optional[np.ndarray] = None
        self.feature_std: Optional[np.ndarray] = None
        self.disrupt_mask: List[float] = [1.0 if c in DISRUPTIVE_CLASSES else 0.0 for c in self.classes]

    def _fit_scaler(self, X: np.ndarray) -> np.ndarray:
        self.feature_mean = np.mean(X, axis=0)
        std = np.std(X, axis=0)
        std = np.where(std < 1e-8, 1.0, std)
        self.feature_std = std
        return (X - self.feature_mean) / self.feature_std

    def _transform(self, X: np.ndarray) -> np.ndarray:
        assert self.feature_mean is not None and self.feature_std is not None
        return (X - self.feature_mean) / self.feature_std

    def predict_proba(self, X: np.ndarray) -> np.ndarray:
        raise NotImplementedError

    def predict(self, X: np.ndarray) -> Tuple[List[str], List[float], np.ndarray]:
        probs = self.predict_proba(X)
        mask = np.asarray(self.disrupt_mask, dtype=np.float64)
        disrupt_scores = np.round(probs @ mask * 100.0, 2).tolist()
        pred_cls = [self.classes[int(i)] for i in np.argmax(probs, axis=1)]
        return pred_cls, disrupt_scores, probs

    def to_artifact(self) -> Dict[str, object]:
        raise NotImplementedError

    def save(self, path: Path | str) -> None:
        p = Path(path)
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(json.dumps(self.to_artifact(), indent=2) + "\n", encoding="utf-8")


class LinearSoftmaxClassifier(BaseLearnedClassifier):
    """L2-regularized multinomial logistic regression optimized via L-BFGS-B."""

    architecture = "linear_softmax"

    def __init__(self, l2: float = 0.5, max_iter: int = 300, model_name: str = "zmra3_linear_v1") -> None:
        super().__init__(model_name=model_name)
        self.l2 = l2
        self.max_iter = max_iter
        self.w1: Optional[np.ndarray] = None
        self.b1: Optional[np.ndarray] = None

    def fit(self, X: np.ndarray, y: np.ndarray) -> "LinearSoftmaxClassifier":
        Z = self._fit_scaler(X)
        n_feat = Z.shape[1]
        n_cls = len(self.classes)
        sw = _class_sample_weights(y, n_cls)
        y_onehot = np.eye(n_cls, dtype=np.float64)[y]

        def loss_and_grad(theta: np.ndarray) -> Tuple[float, np.ndarray]:
            W = theta[: n_feat * n_cls].reshape(n_feat, n_cls)
            b = theta[n_feat * n_cls :]
            probs = _softmax(Z @ W + b)
            ce = -float(np.sum(sw * np.sum(y_onehot * np.log(np.clip(probs, 1e-12, 1.0)), axis=1)))
            reg = 0.5 * self.l2 * float(np.sum(W * W))
            diff = (probs - y_onehot) * sw[:, None]
            gW = Z.T @ diff + self.l2 * W
            gb = np.sum(diff, axis=0)
            return ce + reg, np.concatenate([gW.ravel(), gb])

        init = np.zeros(n_feat * n_cls + n_cls, dtype=np.float64)
        res = minimize(loss_and_grad, init, jac=True, method="L-BFGS-B", options={"maxiter": self.max_iter})
        self.w1 = res.x[: n_feat * n_cls].reshape(n_feat, n_cls)
        self.b1 = res.x[n_feat * n_cls :]
        return self

    def predict_proba(self, X: np.ndarray) -> np.ndarray:
        assert self.w1 is not None and self.b1 is not None
        Z = self._transform(X)
        return _softmax(Z @ self.w1 + self.b1)

    def to_artifact(self) -> Dict[str, object]:
        assert self.w1 is not None and self.b1 is not None
        assert self.feature_mean is not None and self.feature_std is not None
        return {
            "schemaVersion": "1.0.0",
            "modelName": self.model_name,
            "architecture": self.architecture,
            "classes": self.classes,
            "featureNames": self.feature_names,
            "featureMean": np.round(self.feature_mean, 6).tolist(),
            "featureStd": np.round(self.feature_std, 6).tolist(),
            "w1": np.round(self.w1, 6).tolist(),
            "b1": np.round(self.b1, 6).tolist(),
            "disruptMask": self.disrupt_mask,
        }


class MLPClassifier(BaseLearnedClassifier):
    """2-layer ReLU MLP trained with exact analytical gradients via L-BFGS-B."""

    architecture = "mlp_relu"

    def __init__(
        self,
        hidden_dim: int = 12,
        l2: float = 0.25,
        max_iter: int = 400,
        seed: int = 42,
        model_name: str = "zmra3_mlp_v1",
    ) -> None:
        super().__init__(model_name=model_name)
        self.hidden_dim = hidden_dim
        self.l2 = l2
        self.max_iter = max_iter
        self.seed = seed
        self.w1: Optional[np.ndarray] = None
        self.b1: Optional[np.ndarray] = None
        self.w2: Optional[np.ndarray] = None
        self.b2: Optional[np.ndarray] = None

    def _unpack(self, theta: np.ndarray, n_feat: int, n_cls: int):
        h = self.hidden_dim
        i1 = n_feat * h
        i2 = i1 + h
        i3 = i2 + h * n_cls
        W1 = theta[:i1].reshape(n_feat, h)
        b1 = theta[i1:i2]
        W2 = theta[i2:i3].reshape(h, n_cls)
        b2 = theta[i3:]
        return W1, b1, W2, b2

    def fit(self, X: np.ndarray, y: np.ndarray) -> "MLPClassifier":
        Z = self._fit_scaler(X)
        n_feat = Z.shape[1]
        n_cls = len(self.classes)
        h = self.hidden_dim
        sw = _class_sample_weights(y, n_cls)
        y_onehot = np.eye(n_cls, dtype=np.float64)[y]

        rng = np.random.default_rng(self.seed)
        W1_0 = rng.normal(0.0, np.sqrt(2.0 / n_feat), size=(n_feat, h))
        b1_0 = np.zeros(h, dtype=np.float64)
        W2_0 = rng.normal(0.0, np.sqrt(2.0 / h), size=(h, n_cls))
        b2_0 = np.zeros(n_cls, dtype=np.float64)
        init = np.concatenate([W1_0.ravel(), b1_0, W2_0.ravel(), b2_0])

        def loss_and_grad(theta: np.ndarray) -> Tuple[float, np.ndarray]:
            W1, b1, W2, b2 = self._unpack(theta, n_feat, n_cls)
            pre = Z @ W1 + b1
            act = np.maximum(0.0, pre)
            logits = act @ W2 + b2
            probs = _softmax(logits)
            ce = -float(np.sum(sw * np.sum(y_onehot * np.log(np.clip(probs, 1e-12, 1.0)), axis=1)))
            reg = 0.5 * self.l2 * (float(np.sum(W1 * W1)) + float(np.sum(W2 * W2)))

            dlogits = (probs - y_onehot) * sw[:, None]
            gW2 = act.T @ dlogits + self.l2 * W2
            gb2 = np.sum(dlogits, axis=0)
            dact = dlogits @ W2.T
            dpre = dact * (pre > 0.0)
            gW1 = Z.T @ dpre + self.l2 * W1
            gb1 = np.sum(dpre, axis=0)
            return ce + reg, np.concatenate([gW1.ravel(), gb1, gW2.ravel(), gb2])

        res = minimize(loss_and_grad, init, jac=True, method="L-BFGS-B", options={"maxiter": self.max_iter})
        self.w1, self.b1, self.w2, self.b2 = self._unpack(res.x, n_feat, n_cls)
        return self

    def predict_proba(self, X: np.ndarray) -> np.ndarray:
        assert self.w1 is not None and self.b1 is not None and self.w2 is not None and self.b2 is not None
        Z = self._transform(X)
        act = np.maximum(0.0, Z @ self.w1 + self.b1)
        return _softmax(act @ self.w2 + self.b2)

    def to_artifact(self) -> Dict[str, object]:
        assert self.w1 is not None and self.b1 is not None and self.w2 is not None and self.b2 is not None
        assert self.feature_mean is not None and self.feature_std is not None
        return {
            "schemaVersion": "1.0.0",
            "modelName": self.model_name,
            "architecture": self.architecture,
            "classes": self.classes,
            "featureNames": self.feature_names,
            "featureMean": np.round(self.feature_mean, 6).tolist(),
            "featureStd": np.round(self.feature_std, 6).tolist(),
            "w1": np.round(self.w1, 6).tolist(),
            "b1": np.round(self.b1, 6).tolist(),
            "w2": np.round(self.w2, 6).tolist(),
            "b2": np.round(self.b2, 6).tolist(),
            "disruptMask": self.disrupt_mask,
        }


def load_learned_model(path: Path | str) -> BaseLearnedClassifier:
    raw = json.loads(Path(path).read_text(encoding="utf-8"))
    arch = raw["architecture"]
    if arch == "linear_softmax":
        m = LinearSoftmaxClassifier(model_name=raw.get("modelName", "linear"))
        m.w1 = np.asarray(raw["w1"], dtype=np.float64)
        m.b1 = np.asarray(raw["b1"], dtype=np.float64)
    elif arch == "mlp_relu":
        b1 = np.asarray(raw["b1"], dtype=np.float64)
        m = MLPClassifier(hidden_dim=len(b1), model_name=raw.get("modelName", "mlp"))
        m.w1 = np.asarray(raw["w1"], dtype=np.float64)
        m.b1 = b1
        m.w2 = np.asarray(raw["w2"], dtype=np.float64)
        m.b2 = np.asarray(raw["b2"], dtype=np.float64)
    else:
        raise ValueError(f"unsupported architecture: {arch}")
    m.classes = list(raw["classes"])
    m.feature_names = list(raw["featureNames"])
    m.feature_mean = np.asarray(raw["featureMean"], dtype=np.float64)
    m.feature_std = np.asarray(raw["featureStd"], dtype=np.float64)
    m.disrupt_mask = list(raw.get("disruptMask", [1.0 if c in DISRUPTIVE_CLASSES else 0.0 for c in m.classes]))
    return m
