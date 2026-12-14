# 数据来源、sha256 与生成口径

本文件覆盖工作台使用的每一类科学输入。机器可读清单：

- `services/mol-core-go/internal/decision/testdata/profile_manifest.json`
- `web/build_manifest.json`
- `evidence/benchmark_holdout.json` 中的 `datasetSha256`

哈希均为文件原始字节的 SHA-256。重新生成后若输入不变，`zmra3_data.go`、画像 manifest、决策向量和 Web 快照必须逐字节不变（`make verify` 第 8 步）。

## 1. ZmRA3 AlphaFold 结构

| 项 | 值 |
|---|---|
| 文件 | `services/mol-core-go/internal/apiserver/data/AF-Q1W5S8.pdb` |
| 来源 | AlphaFold DB，`AF-Q1W5S8-F1-model_v4`；UniProt `Q1W5S8` |
| 长度 | 361 个 Cα；残基编号 1–361 |
| sha256 | `db605de7c8bde6be98990b8c854ca5c60fdd94f21f77d26946c72c040a3ab701` |
| 用途 | 3D 坐标、Cα pLDDT/B-factor、CN10、序列、Ramachandran/肽键/HAD 审计 |
| 注意 | AlphaFold 预测模型，不是实验晶体结构；N 端低 pLDDT 区域不应被解释为确定构象 |

## 2. T6P 参考坐标（不是对接 pose）

| 项 | 值 |
|---|---|
| 文件 | `services/mol-core-go/internal/decision/testdata/T6P_legacy_ref.pdb` |
| 来源 | 从旧版前端内嵌 `t6p` 坐标恢复的 36 个原子；原始对接/晶体来源无法从仓库证明 |
| sha256 | `453e0f362a8f2eb5a5a8702cf9a20cbee7170f02a1abcd3de5ec21c26cf3d9aa` |
| 用途 | 仅作为 `pocketDistAng` 的固定参考点集：取全部原子的算术质心 |
| 明确限制 | **不是**本次重新对接得到的构象，也没有证据表明它是晶体配体；不得据此宣称 T6P 结合模式、亲和力或“真实口袋” |

`pocketDistAng` 的口径：

```text
center = (mean_x, mean_y, mean_z) over all 36 reference atoms
pocketDistAng(i) = ||CA_i - center||₂，四舍五入到 0.01 Å
```

## 3. 保守度：estimated-legacy，不是 MSA 结果

| 项 | 值 |
|---|---|
| 文件 | `services/mol-core-go/internal/decision/testdata/conservation_estimated.tsv` |
| sha256 | `80d5475f6d026c49f78bc32ba0918d841fbadb43891845c6786e9f6b87be829e` |
| 来源 | 旧版 `zmra3_data.go` 的 `Conservation` 列；仓库中没有对应 MSA、ClustalO 输出或序列权重 |
| 状态 | **estimated-legacy（估计值）**；不能称为“ClustalO 实测保守度” |
| 前端/API 标记 | `ZmRA3ConservationSource`、`descriptorSource`、来源浮层备注 |

若未来获得 MSA，应新增 `conservation_msa.tsv`、MSA 文件及其 sha256，并在独立变更中重新校准模型；不得静默替换该列。`internal/msa` 的 Shannon 熵实现只用于用户主动提交的比对，不证明上述历史列的来源。

## 4. 结构画像生成

输入：

1. `AF-Q1W5S8.pdb`
2. `T6P_legacy_ref.pdb`
3. `conservation_estimated.tsv`

命令：

```bash
cd scripts/gen_zmra3_profile
go run . -root ../..
```

输出：

- `services/mol-core-go/internal/decision/zmra3_data.go`
- `services/mol-core-go/internal/decision/testdata/profile_manifest.json`

算法：

- `sequence`：按 PDB 残基号升序读取每个 `ATOM` Cα 的三字母残基名。
- `CN10`：与当前 Cα 欧氏距离 `≤10.0 Å` 的其他 Cα 数量（排除自身）。
- `PLDDT`：Cα 记录 PDB B-factor 列，保留两位小数。
- `PocketDistAng`：见第 2 节。
- `Conservation`：直接读取估计表，**不由生成器计算**。

生成文件头包含 `// Code generated ... DO NOT EDIT.` 与三个输入 sha256；不写入时间戳。

## 5. 5DXL 实验结构与 US-align fixture

| 项 | 值 |
|---|---|
| 文件 | `services/mol-core-go/testdata/5DXL.pdb` |
| 来源 | RCSB PDB `5DXL`，*Aspergillus fumigatus* 海藻糖-6-磷酸磷酸酶，1.57 Å 实验结构 |
| sha256 | `524b222f4eeba263fc99cb9074b0157044a81949cd474ea05093a344c7998f7d` |
| 用途 | 外部同源结构、生物审计测试、US-align 对拍 |
| US-align 原始输出 | `services/mol-core-go/testdata/usalign_zmra3_5dxl.txt`，sha256 `58543c819ed3135675cb15121b296d088bc0bff5881b9851200cf84ed91d00d9` |

US-align 使用本地编译的官方源码版本 `20261019` 生成；**CI 不下载、不依赖 US-align 二进制**。fixture 中的关键值：

```text
Length of Structure_1: 361 residues
Length of Structure_2: 272 residues
Aligned length= 246, RMSD=   4.64
TM-score= 0.52175 (normalized by length of Structure_1: L=361)
TM-score= 0.66330 (normalized by length of Structure_2: L=272)
```

## 6. 突变基准

| 数据集 | 用途 | sha256 |
|---|---|---|
| `datasets/zmra3_mutation_benchmark_dev22.json` | dev / train-fit，22 条 | `3e7d0828b6d38f100e2c19a12e174202d640ffb82152282994333b531b455f31` |
| `datasets/zmra3_mutation_benchmark_dev30.json` | dev / train-fit，30 条 | `2bd610083cf038af6c06e96dd349274264d6d8f8783ab1ee27d271a45f858b08` |
| `datasets/zmra3_holdout_v1.json` | 外部留出，n=30 | `c41b1668e0cea7518048540fe27eee8967b5d2fd37cc52601b2feaa2f0ad36a5` |
| `datasets/zmra3_holdout_esm2_scores.json` | ESM-2 8M 外部零样本分数，n=30 | `4521e7726a41bb3a99e04bdd83335ba2d4ca8ad21206983f2f19a5c360be5f79` |

ESM-2 模型为 `facebook/esm2_t6_8M_UR50D`，revision `c731040fcd8d73dceaa04b0a8e6329b345b0f5df`。可用 `HF_ENDPOINT=https://hf-mirror.com python3 scripts/run_esm_baseline.py` 重新生成（需要可选的 PyTorch/Transformers/SciPy；`make verify` 不安装也不联网）。测试只读取已提交的分数 fixture。

Holdout 的每条记录含 DOI/PMID、证据摘要、标签确定人、日期、`labelsFixedBeforeModelScores=true` 与初始为 `null` 的 `modelScoresGeneratedAt`。标签协议见 `datasets/holdout_label_protocol.md`。

## 7. 前端第三方代码

以下文件提交在 `web/vendor/`，构建时原样内联：

- Three.js r128（MIT）
- Lucide `0.460.0`（ISC）
- Tailwind CSS browser build `3.4.17`（MIT；仅作为运行时样式编译器）

构建后 `docs/index.html` 不包含 `<script src=...>`、CDN 主机名或字面 `https://`。第三方许可证头保留在各自文件中。

## 8. 无法复现或未做的事项

- 没有原始 MSA，因此历史保守度只能标为估计值。
- 没有原始 T6P 对接日志、受体预处理、网格盒或 Vina 分数，因此不报告对接亲和力。
- 没有 FoldX、PROVEAN、SIFT 或 ESM-1v 的本地预测；外部预测器基线为 ESM-2 8M 零样本分数与 Grantham 距离阈值。
- SASA、FreeSASA、MDAnalysis、MDTraj、PyRosetta、DiffDock 等 ToolUniverse 项均为 **MolStudio 几何代理**，不是外部包的真实输出。
