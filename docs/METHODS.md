# Methods（可复现计算口径）

本文描述 v13.0.0 的叠合、突变决策、基准与存证算法。所有实现均可由 `make verify` 重跑；数值原始记录在 `evidence/`。

## 1. 结构解析与残基集合

PDB/mmCIF 由 `internal/parser` 解析。叠合只使用每个蛋白链的 Cα 原子；同一链、同一残基号的 alternate conformer 保留首个合法记录，多链时选择 Cα 数最多的链。残基顺序按文件中的链内顺序保留；`ResSeq`、链 ID 与三字母残基名进入结果映射。

生物审计另用 N/CA/CB 的有符号三重乘积检查 L-氨基酸手性；镜像或 D-型中心会产生 `chiralityOutliers` 并扣分。缺失残基编号区间计入 `chainBreaks`。

ZmRA3 画像的 `CN10` 为其他 Cα 与当前 Cα 欧氏距离 ≤10.0 Å 的数量。`pocketDistAng` 为 Cα 到固定 T6P 参考原子集质心的距离；该参考集不是对接 pose。`pLDDT` 直接取 Cα 的 B-factor 列。保守度为无法从 MSA 复现的历史估计列，明确标记 `estimated-legacy`。

## 2. 对应关系先于拟合

### 2.1 有序列信息

对两条序列执行全局 Needleman–Wunsch 比对，替换矩阵为 NCBI 顺序 `ARNDCQEGHILKMFPSTWYV` 的 BLOSUM62。仿射缺口参数为：

```text
gap open = -11
gap extension = -1
```

三个动态规划状态分别为 match、mobile-gap、target-gap；回溯只接受两条序列均非 gap 的位置作为初始 Cα 配对。未知残基 `X` 的 BLOSUM 分数记为 0。

### 2.2 无序列信息

坐标-only API 不假定数组下标相同，而使用两种与刚体变换无关的候选对应：

1. **有序偏移搜索**：枚举所有整数偏移，对每个重叠区间做 Kabsch，按 RMSD 与重叠长度选择候选。该方法恢复“N 端截掉 10 个残基”的平移编号错位。
2. **距离指纹**：每个残基取到其余残基的最近 12 个距离并排序；以指纹均方根差 ≤0.20 Å 生成候选，按误差贪心、一对一使用。该方法恢复同一结构坐标数组被随机打乱的情形。

### 2.3 刚体拟合

对给定配对执行 Kabsch/Horn 四元数最大特征向量法，求最优旋转 `R` 和平移 `t`，最小化：

```text
Σ_i ||R·p_i + t - q_i||²
```

不使用镜像解。每次拟合后将 mobile 全部坐标变换到 target 坐标系。

### 2.4 迭代精修

每个初始候选最多执行 5 轮近邻重选：

- 对每个 mobile Cα 找最近 target Cα；
- 只保留距离 ≤4.5 Å 且互为最近邻、一对一的配对；
- 用新配对重新 Kabsch；配对集合不变或达到轮数上限后停止。

随后执行最多 8 轮 TM-align 风格的结构距离 DP：

```text
S(i,j) = 1 / (1 + d_ij² / d0²)
```

采用自由末端缺口；当前对角路径后的缺口罚为 `-0.6` 或 `0`（两组候选分别运行）。每轮用距离 ≤`d0+1` 的配对拟合，并保留 TM 总和最高的映射。最终评分配对来自结构/序列映射中距离 ≤`2·d0` 的唯一配对，并可补充 ≤4.5 Å 的未使用近邻。多个候选按 target 归一化的 TM 总和择优。

## 3. RMSD、TM-score 与 GDT-TS

令最终配对数为 `N_ali`，配对距离为 `d_i`。RMSD 为：

```text
RMSD = sqrt(Σ d_i² / N_ali)
```

TM-score 的尺度按 Zhang & Skolnick 原式：

```text
d0(L) = max(0.5, 1.24·cbrt(max(16, L) - 15) - 1.8)
TM(L) = (1/L) · Σ_i 1 / (1 + (d_i/d0(L))²)
```

本实现同时报告：

- `tmByTarget`：`L = L_target`，对应历史字段 `tmScore`；
- `tmByMobile`：`L = L_mobile`；
- `tmNormMax = max(tmByTarget, tmByMobile)`；
- `tmNormMin = min(tmByTarget, tmByMobile)`；
- `coverageMobile = N_ali/L_mobile`；
- `coverageTarget = N_ali/L_target`；
- `coverage = N_ali/min(L_mobile,L_target)`。

GDT-TS 使用最终配对集合：

```text
GDT-TS = (fraction(d≤1) + fraction(d≤2) + fraction(d≤4) + fraction(d≤8)) / 4
```

`perResDist` 与 `pairs` 给出每个配对的距离、数组索引及 PDB 残基号，便于审计。

## 4. US-align 对拍

ZmRA3（361 aa）与 5DXL（272 aa）的固定 US-align 20261019 输出：

| 指标 | US-align | MolStudio |
|---|---:|---:|
| Aligned pairs | 246 | 235 |
| RMSD (Å) | 4.64 | 4.57 |
| TM normalized by mobile/Structure_1 | 0.52175 | 0.5163 |
| TM normalized by target/Structure_2 | 0.66330 | 0.6585 |

配对数差异为 `|235−246|/246 = 4.47%`。CI 只读取 `testdata/usalign_zmra3_5dxl.txt`，不执行外部二进制。复现：

```bash
cd services/mol-core-go
go test -v ./internal/geom -run 'TestSuperposeInvariance|TestSuperposeMatchesUSalignFixture'
```

三条不变性的实测：

| 测试 | 实测 |
|---|---|
| 自身对自身 | 361 对，RMSD 0.0000 Å，TM 1.0000 |
| N 端去掉 10 个残基 | 351 对，RMSD 0.0000 Å |
| 随机打乱坐标顺序 | 361 对，RMSD 0.0000 Å，TM 1.0000；与恒等 TM 差 0 |

## 5. 突变决策模型

`internal/decision` 是一组**启发式、经 dev 集校准的结构/进化评分**，不是 FoldX、Rosetta 或自由能微扰。对突变 `wt→mt`、位置 `p`：

- BLOSUM62 与 Grantham（1974）距离描述替换的进化/理化幅度；
- `rawBurial = min(1, CN10/22)`；
- 口袋距离的平滑 cavity attenuation：

```text
cavityFactor = 0.44 + 0.56 / (1 + exp(-1.2·(pocketDistAng-11.2)))
effBurial = rawBurial · cavityFactor
```

- 催化位点（Motif I 108–112、146、278、304、308）在 `pocketDistAng≤14` 时 `cavityFactor≤0.46`；
- 折叠风险、ΔΔG 代理、催化扰动概率、月光蛋白保留与解耦分由 `effBurial`、体积/疏水性/电荷变化、Grantham、BLOSUM、保守度和 IDR/NLS 开关的固定公式组合；
- `mjContactDdg` 是 Miyazawa–Jernigan 接触能量尺度的代理，不是真实统计势 ΔΔG；
- `ddgUncertainty` 是按 IDR/pLDDT/风险区间分档的经验误差项，**不是后验置信区间**；
- `confidence` 仅在调用方提供真实 pLDDT 时给出；缺失时为 0 且 `confidenceAvailable=false`，不再借用 ZmRA3 的 B-factor；
- `descriptorSource` 标明 `caller-supplied-descriptors` 或 `estimated-legacy-profile`。

四分类规则按优先级为：

1. `foldRisk≥70` → `Core_Destabilizing`
2. 催化概率与折叠风险满足催化解耦条件 → `Catalytic_Uncoupled`
3. IDR/NLS 且低折叠风险 → `Decoupled_Editing_Target`
4. 其余（含中危口袋壁）→ `Moderate_or_Neutral`

这些阈值来自开发轮次，不能把 dev 集上的 100% 当作泛化证据。

## 6. 基准设计与统计

### 6.1 数据划分

- `dev22`、`dev30`：`split=dev`，允许继续调参；所有指标标注 **train-fit，不用于结论**。
- `holdout_v1`：n=30，`split=holdout`，与 dev 无相同突变。每条记录有 DOI/PMID、证据摘要、标签确定人/日期、标签先于模型分数固定的声明。
- Holdout 主要二分类终点是**分子折叠/催化完整性**：`disruptive` vs `neutral`，不是产量、分枝、抗旱或适合度。
- 四分类是附加信息；每类仅 7–8 条，未达到每类 n≥10，因此主结论使用二分类。

多数标签并非 ZmRA3 直接实验：`S167N`、`P141S`、`P175S` 有旁系同源 TPP4 证据转移，其余为 motif/结构推断或低置信保守替换。协议预先声明了这一限制及敏感性分析方向；没有人类独立复核。

### 6.2 指标

混淆矩阵行是真实类别、列是预测类别。每类计算：

```text
Precision = TP/(TP+FP)
Recall    = TP/(TP+FN)
F1        = 2PR/(P+R)
Macro-F1  = 各类 F1 的算术平均
```

Accuracy 的 Wilson 95% 区间使用 `z=1.959963984540054`：

```text
center = (p + z²/(2n)) / (1+z²/n)
half   = z·sqrt(p(1-p)/n + z²/(4n²)) / (1+z²/n)
CI     = [max(0,center-half), min(1,center+half)]
```

### 6.3 预声明基线

1. **多数类**：恒预测 holdout 中占多数的 `disruptive`（19/30）。
2. **BLOSUM62 阈值**：`BLOSUM62(wt,mt) ≤ -1` 判为 disruptive，否则 neutral；阈值在 holdout 评估前固定。
3. **Grantham 外部理化距离阈值**：`Grantham(wt,mt) ≥ 100` 判为 disruptive，否则 neutral。Grantham 是外部理化替换距离，不是监督式效应预测器。
4. **ESM-2 零样本 masked-marginal**：`facebook/esm2_t6_8M_UR50D`（revision `c731040fcd8d73dceaa04b0a8e6329b345b0f5df`），在突变位点 mask 后计算 `logP(mt)-logP(wt)`；`score < 0` 判为 disruptive。阈值 0 在 holdout 评估前固定，未用标签调参。分数 fixture 已入库，测试不联网；它不是 ESM-1v 或 FoldX。

### 6.4 实测结果

四分类（n=30）：

```text
Accuracy = 73.33%，Wilson95 = [55.55%, 85.82%]，Macro-F1 = 0.7417
```

矩阵（顺序：Core, Catalytic, Decoupled, Moderate）：

```text
[[7, 0, 0, 0],
 [1, 6, 0, 1],
 [0, 0, 5, 2],
 [0, 4, 0, 4]]
```

| 类别 | support | Precision | Recall | F1 |
|---|---:|---:|---:|---:|
| Core_Destabilizing | 7 | 0.8750 | 1.0000 | 0.9333 |
| Catalytic_Uncoupled | 8 | 0.6000 | 0.7500 | 0.6667 |
| Decoupled_Editing_Target | 7 | 1.0000 | 0.7143 | 0.8333 |
| Moderate_or_Neutral | 8 | 0.5714 | 0.5000 | 0.5333 |

二分类：

| 方法 | Accuracy | Wilson 95% CI | Macro-F1 | TP/FP/TN/FN |
|---|---:|---:|---:|---:|
| MolStudio 四分类映射 | 83.33% | [66.44%, 92.66%] | 0.8238 | 16/2/9/3 |
| 多数类 | 63.33% | [45.51%, 78.13%] | 0.3878 | 19/11/0/0 |
| BLOSUM62 ≤ −1 | 63.33% | [45.51%, 78.13%] | 0.6297 | 11/3/8/8 |
| Grantham ≥100 | 56.67% | [39.20%, 72.62%] | 0.5661 | 9/3/8/10 |
| ESM-2 masked-marginal <0 | 76.67% | [59.07%, 88.21%] | 0.7436 | 16/4/7/3 |

ESM-2 分数与 severityTier 的 Spearman ρ = **−0.3108**（n=30，p=**0.0946**）；在 α=0.05 下不显著。该相关是描述性结果，不能宣称具有育种预测校准能力。逐点数据见 `evidence/esm2_baseline.json` 与 `evidence/esm2_scores.csv`。

主要错误包括：`T112S`、`S146T` 被误判为催化破坏；`D304E`、`K278R` 被过度判为催化破坏；`S167N` 与两个 TPP4 来源的 Pro→Ser 案例被漏判。逐突变预测见 `evidence/benchmark_holdout.json` 的 `predictions`。

## 7. 数字溯源与存证

HTTP 计算响应带：

```text
X-Computation-Function
X-Input-SHA256
X-Backend-Version
X-Computed-At
X-Provenance (JSON)
```

请求体先规范化为 JSON（对象键由 `encoding/json` 排序），再计算 sha256；GET 请求以路径和查询串作为输入摘要。默认 PDB 审计额外使用 PDB 原始字节哈希。

快照只哈希确定性输入：

```text
canonical = {"schemaVersion":1,"structureId":...,"pmlScript":...,"metrics":{...}}
sha256 = SHA256(canonical)
```

`computedAt`/`timestamp` 与 `measurements` 是回执中的独立字段，不参与哈希。`POST /api/v1/provenance/verify` 支持 `receipt` 或 `structureId/pmlScript/metrics + sha256`；篡改任一输入都会使 `valid=false`。该机制提供完整性复验，**不提供数字签名、时间戳权威或链上锚定**。

## 8. 复现命令

```bash
make verify
# 仅基准：
cd services/mol-core-go
go test -v ./internal/decision -run TestHoldoutDatasetAndReport
# 仅叠合：
go test -v ./internal/geom -run 'TestSuperposeInvariance|TestSuperposeMatchesUSalignFixture'
# 仅审计：
go test -v ./internal/qc -run TestRunBioAuditRealZmRA3And5DXL
```
