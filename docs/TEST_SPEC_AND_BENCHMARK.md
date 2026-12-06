# RA3·MolStudio v9.0 测试规范与决策模型基准报告

## 1. 基准数据集规范 (`datasets/zmra3_mutation_benchmark_v9.{json,csv}`)
- **参考序列**：UniProt `Q1W5S8`（*Zea mays* RAMOSA3，361 aa，逐位点断言校验零偏差）
- **结构与进化数据源**：`AF-Q1W5S8.pdb`（AlphaFold DB v6 真实主链/Cα 坐标与 pLDDT）、AutoDock Vina 实测 `docked_T6P.pdb` 活性中心 `(4.56, 5.36, -3.55)`、10 物种真实 ClustalO 多序列比对香农熵保守度，以及实验晶体基准 [PDB: 5DXL](https://www.rcsb.org/structure/5DXL)（*A. fumigatus* TPP，1.573 Å）。
- **四分类标签体系（共 22 个经序列与文献/结构双重验证的突变）**：
  1. `Core_Destabilizing`（5 项）：`A335T`（*ra3-rzl4*，Klein et al. 2022 PNAS）、`G303V`、`M215R`、`F298D`、`I302P`
  2. `Catalytic_Uncoupled`（8 项）：`D108A`、`D108N`、`D110E`（Claeys et al. 2019 *Nature Plants*）、`D110A`、`T112A`、`S146A`、`K278A`、`D304N`
  3. `Decoupled_Editing_Target`（6 项）：`S68D`（`S68-P69` MAPK/CDK 基序）、`T27D`（`R24-H25-F26-T27-S28` 激酶基序）、`S67D`、`K351A`、`A353S`、`L352I`
  4. `Moderate_or_Neutral`（3 项）：`R148A`、`E240Q`、`K275A`

## 2. 决策模型 v9.0 数学特征与校准
- **物理化学与进化特征**：Zamyatnin 侧链体积差 $\Delta V$、Kyte-Doolittle 疏水性差 $\Delta H$、pH 7.4 电荷变化 $\Delta q$、**Grantham (1974) 理化距离** $D_G \in [0, 215]$、**NCBI BLOSUM62** 替换对数似然分。
- **平滑活性腔衰减函数**：对面向水性底物口袋的残基采用连续 Logistic 衰减 $f_{\text{cavity}}(d) = 0.44 + \frac{0.56}{1 + e^{-1.2(d - 11.2)}}$，消除硬阈值跳变并准确区分口袋催化解耦位点（`D110E`）与深层疏水核心禁区（`A335T`）。
- **实测基准成绩（`go test -v ./internal/decision`）**：
  - **Overall Accuracy**：`95.5%`（`21/22`）
  - **Macro-F1**：`0.935`（`Core_Destabilizing: 1.000`、`Decoupled_Editing_Target: 1.000`、`Catalytic_Uncoupled: 0.941`、`Moderate_or_Neutral: 0.800`）
  - **Spearman 秩相关系数 $\rho$**：`0.884`

## 3. 分层测试与 CI 质量门禁规范
| 测试层级 | 目标包 / 入口 | 强制门禁标准 |
| :--- | :--- | :--- |
| 决策模型基准回归 | `internal/decision` (`TestDecisionModelV9BenchmarkDataset`) | Accuracy $\ge 85\%$、Macro-F1 $\ge 0.85$、核心对照组 `D110E`/`A335T`/`S68D` 零回归 |
| 生物学真实性审计 | `internal/qc` (`TestRunBioAuditRealZmRA3And5DXL`) | `AF-Q1W5S8` & `5DXL` Ramachandran 优势区 $\ge 90\%$、肽键异常 `0`、HAD Motif I/III/IV `PASS` |
| OIDC 1.0 协议安全 | `internal/auth` (`TestOIDCDiscoveryPKCEAndTokenExchange`) | Discovery 端点解析、PKCE S256 挑战校验、ID Token `aud`/`nonce`/`exp` 验证、HS256 会话签名 |
| 个人项目隔离 | `internal/workspace` (`TestOIDCProjectStoreCRUDAndPrivacy`) | 私有项目仅对 `OwnerSub` 可见，跨用户 `sub` 访问返回拒绝 |
| 几何与进化算法 | `internal/geom`, `internal/msa`, `internal/parser` | Kabsch RMSD / TM-score / GDT-TS 误差 $< 0.1\text{ Å}$；真实 ClustalO 10 序列香农熵一致 |
| MyGo 原生 UI 与端到端 | `cmd/desktop`, `cmd/server` | MyGo Native GPU `980×660` 零崩溃渲染；六平台 `CGO_ENABLED=0` 零错误编译；`/mcp` 5 工具实测响应 |
