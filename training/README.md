# RA3·MolStudio 决策模型训练与校准框架

本目录提供一套零重依赖（仅需 `numpy` + `scipy`）、严格防数据泄露、与 Go 零 CGO 生产引擎精确对齐的突变决策模型训练与校准框架。

## 核心能力

1. **双模式训练范式**
   - **物理先验参数校准（`train-physics`）**：基于 `scipy.optimize`（Differential Evolution + Powell）在物理约束范围内优化可解释生物物理参数（Eriksson 非对称体积系数、Pace-Scholtz 螺旋倾向尺度、HAD-IIB 催化调制、分类阈值），并对文献先验施加 L2 正则化，导出 Go 可直接加载的 `params.json`。
   - **监督学习残差/分类器训练（`train-ml`）**：提取与 Go `ExtractFeatureVector` 位级一致的 16 维生物物理+进化特征，支持 L2 正则化多项逻辑回归（`linear_softmax`）与两层 ReLU 神经网络（`mlp_relu`），导出 Go 零 CGO 原生可加载的 `model_weights.json`。
2. **严格防泄露机制**
   - 每次训练前强制运行 `assert_no_holdout_leakage`，若训练集与锁定 Holdout（`datasets/zmra3_holdout_v1.json`）存在任何突变重叠，直接抛出 `LeakageError` 终止训练。
   - 默认采用 **按残基位点分组交叉验证（`group_position`）**，防止同一残基位点的不同替换跨折泄露。
3. **Go/Python 精确一致性与零 CGO 部署**
   - `verify-parity` 针对 `services/mol-core-go/testdata/decision_vectors.json` 全量 100 条向量逐字段校验（容差 `1e-6`）。
   - 训练导出的 `model_weights.json` 可通过环境变量 `MOLSTUDIO_LEARNED_MODEL=/path/to/model_weights.json` 直接被 Go 服务加载（无需 Python 或 CGO 运行时）。

## 快速开始

```bash
# 1. 验证 Python 与 Go 物理引擎数值 100% 一致
python3 scripts/train_decision_model.py verify-parity

# 2. 审计训练集与 Holdout 零泄露
python3 scripts/train_decision_model.py check-leakage

# 3. 物理先验参数校准（默认使用 DEV30 + 5 折位点分组 CV）
python3 scripts/train_decision_model.py train-physics \
  --config training/configs/physics_calibration.json \
  --eval-holdout

# 4. 训练监督学习模型（Linear Softmax 或 2-layer MLP）并导出 Go 权重
python3 scripts/train_decision_model.py train-ml \
  --config training/configs/ml_linear.json \
  --eval-holdout

python3 scripts/train_decision_model.py train-ml \
  --config training/configs/ml_mlp.json \
  --eval-holdout

# 5. 在锁定 Holdout 或自定义数据集上独立评估任意产物
python3 scripts/train_decision_model.py evaluate \
  --dataset datasets/zmra3_holdout_v1.json \
  --weights training/runs/ml_linear_dev30/model_weights.json
```

或直接通过 `Makefile` 一键运行：

```bash
make train-parity
make train-physics
make train-ml
make test-train
```

## 接入自定义实验 / DMS 数据集

支持标准 JSON（`{"records": [...]}`）或 CSV 文件：
- **四分类实验表**：至少包含 `mutation`（如 `D110E`）与 `expectedClass`（可选 `binaryLabel`、`severityTier`、`cn10`、`pocketDistAng`、`conservation`、`plddt`；ZmRA3 位点若省略结构描述子会自动从 `zmra3_data.go` 补全）。
- **DMS 连续分数表**：包含 `mutation` 与 `dms_score`（自动映射破坏类别与严重度排序）。

## 部署到 Go 后端

```bash
MOLSTUDIO_LEARNED_MODEL=training/runs/ml_linear_dev30/model_weights.json \
  make run
```
