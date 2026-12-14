# ACCEPTANCE — v13.0.0 验收对照

验收基线：`ra3-molstudio@577ecf0`；当前分支：`feat/v13-credibility`。  
实测环境：Linux/amd64，Go **1.27.3**，Chromium + SwiftShader（仅浏览器抽查）。  
总门禁命令：`make verify`（等价 `bash verify.sh`）。本次完整运行退出码 **0**，汇总见 `evidence/verify_summary.txt`。

> 判定是可执行的；下表“实测”均指向 `evidence/` 或可重跑测试。评分中的自评不替代外部评审。

## 5.1 硬门禁（P0）

| ID | 要求 | 实测 | 判定 | 复现命令 | 备注 |
|---|---|---|---|---|---|
| **P0-1** | 零假数据；面板可溯源；后端不可用时不显示伪造数值 | 数值 toast 门禁无命中；16 个主要面板初始无数字；file:// 无后端时 `hdr/alRmsd/drScore/qcRama/bpMW/mDDG` 均为 `—`；mDDG、alRmsd、drScore、qcRama、bpMW 的来源均含函数名 + `0x…` sha256 + 版本 + UTC/封存时间 + 离线标记 | **PASS** | `grep -rnE "toast\\('[^']*[0-9]+\\.[0-9]" web/template.html docs/index.html`；打开 `docs/index.html`；`node scripts/browser_check.mjs file://$PWD/docs/index.html`（需 CDP Chromium） | 浏览器原始记录：`evidence/browser_offline_check.json`。离线快照只在点击后显示，且明确标记 |
| **P0-2** | 叠合三不变性 | 恒等 **361 对，0.0000 Å，TM 1.000000**；N 端截 10：**351 对，0.0000 Å**；随机打乱：**361 对，TM 1.0000，ΔTM=0.000000** | **PASS** | `cd services/mol-core-go && go test -v ./internal/geom -run TestSuperposeInvariance` | `evidence/superpose_invariance.log` |
| **P0-3** | 与 US-align 对拍 | TM 最大差 **0.00545**（target：0.6585 vs 0.66330；mobile：0.5163 vs 0.52175）；RMSD 差 **0.07 Å**（4.57 vs 4.64）；配对数差 **4.47%**（235 vs 246） | **PASS** | `go test -v ./internal/geom -run TestSuperposeMatchesUSalignFixture` | fixture：`testdata/usalign_zmra3_5dxl.txt`；CI 不依赖 US-align 二进制 |
| **P0-4** | 基准不再 in-sample | holdout **n=30**；每条有 DOI/PMID、证据摘要、确定人/日期、`labelsFixedBeforeModelScores=true`；含 **6 个显式 conflict/neutral**；4×4 矩阵、每类 P/R/F1、Wilson CI、4 个基线齐全；dev22/dev30 标 `split:dev` 且 train-fit | **PASS** | `go test -v ./internal/decision -run TestHoldoutDatasetAndReport`；查看 `datasets/zmra3_holdout_v1.json` | `evidence/benchmark_holdout.json/.log`。四分类每类 7–8 条，主结论为二分类；标签多为推断，见已知局限 |
| **P0-5** | ID Token 验签 | `alg:none`、错签名、错 `iss`、错 `aud`、未知 `kid` 均拒绝；HTTP callback 前三种及 unknown kid 均 **401**；合法 RS256 对照 **302**；ES256 单测通过 | **PASS** | `go test -v ./internal/auth -run TestIDTokenRejectsForgedSignature`；`go test -v ./cmd/server -run TestIDTokenForgeryRejectedAtHTTPCallback` | `evidence/oidc_forged_signature.log`、`evidence/http_forged_id_tokens.txt` |
| **P0-6** | 一条命令可复现；干净源码副本退出 0 | 主工作树 `make verify` **rc=0**；另从本地 git clone 后删除 `evidence/` 与 `dist/` 的干净工作树运行同一脚本 **rc=0**，见 `evidence/clean_clone_verify.log` | **PASS** | `make verify`；干净副本 `bash verify.sh --repo <copy>` | 六平台构建、覆盖率、生成器幂等与全部 grep 门禁均包含 |

## 5.2 计分项（P1）

| ID | 要求 | 实测 | 判定 | 复现命令 | 备注 |
|---|---|---|---|---|---|
| **M1** | 前端单一真源 + 离线自包含（15） | `web/template.html` + vendor + Go 构建；四份 HTML md5 均为 **`0fb4e9697d248acc9336b5770dbcb474`**；`https://` **0**、CDN **0**；file:// 实测 WebGL canvas、pLDDT color attribute、3D 面板可用；重复构建 diff 为空 | **PASS 15/15** | `make web`；`md5sum docs/index.html services/mol-core-go/cmd/{server,desktop}/web/index.html`；`grep -c 'https://' docs/index.html` | 无 WebGL 环境有明确降级提示；未逐一测试所有浏览器 |
| **M2** | Go/JS 决策模型对拍（12） | **100 条有效 + 9 条非法**向量，覆盖 IDR/NLS/催化/pos1/pos361/非法代码；Go 输出与 gzip JS 快照逐字段一致；全表 **7220** 条 | **PASS 12/12** | `go test -v ./internal/decision -run TestDecisionVectorsGoAndGeneratedJavaScriptMatch` | `testdata/decision_vectors.json`；容差由 JSON 数值确定性保证（远小于 1e-6） |
| **M3** | 数据管线可复现（12） | PDB/T6P/estimated-conservation 三输入 sha256 写入文件头与 manifest；重跑画像和 Web 快照 `data_idempotence.diff` 为空；`DATA_PROVENANCE.md` 覆盖 PDB/T6P/MSA 状态 | **PASS 12/12** | `make data`；`bash verify.sh` 第 8 步 | 没有真实 MSA，保守度明确标 `estimated-legacy`；T6P 不是 docking pose |
| **M4** | HTTP 健壮性（12） | 2 MiB body（已知与 chunked）**413**；四个超时非零；SIGTERM 风格 shutdown **134 ms** 且在途请求 **200**；MCP burst=1 时第二个请求 **429** + Retry-After；CORS 白名单 | **PASS 12/12** | `go test -v ./internal/apiserver -run 'TestBodyLimitAndCORS|TestMCPInitializeListCallErrorsAndRateLimit'`；`go test -v ./cmd/server -run TestGracefulShutdownCompletesInflightRequest` | `evidence/graceful_shutdown.log` |
| **M5** | 覆盖率（12） | apiserver **75.1%**、decision **93.4%**、geom **95.2%**、全仓 **82.8%**，均过门禁 | **PASS 12/12** | `go test -cover ./internal/apiserver ./internal/decision ./internal/geom`；`go tool cover -func=evidence/coverage.out | tail -1` | `evidence/coverage_packages.log`、`evidence/coverage.txt` |
| **M6** | 文档与实测一致（10） | README/METHODS/TEST_SPEC/USER_GUIDE 的当前数字均来自 evidence；旧 95.5/0.935 不再作为成果；旧固定叠合/成药性数字只在 EVIDENCE/CHANGELOG 的“更正前”语境保留 | **PASS 10/10** | `grep -RInE '95\\.5|0\\.935' README.md docs/`；对照 `evidence/` | 文档明确区分 dev train-fit、holdout、US-align 和估计输入 |
| **M7** | 版本一致（8） | `VERSION=13.0.0` 为唯一普通文件；root/module 为符号链接；`/health`、manifest、窗口标题、README、docs 页均读取/嵌入该版本；CI `1.27.x` 与 `go.mod 1.27.3` 同 minor | **PASS 8/8** | `cat VERSION`；`curl /api/v1/health`；`grep go-version .github/workflows/ci-and-pages.yml`；`verify.sh` 旧版本 grep | `internal/version/version.go` 使用 `//go:embed` |
| **M8** | 存证可复验（7） | 同输入两次 sha 相同；verify 原件 `valid=true`；篡改 structure/PML/metric 后 `valid=false`；时间戳不参与哈希 | **PASS 7/7** | `go test -v ./internal/provenance`；HTTP 测试 `TestSnapshotDeterminismAndTamperVerification` | `evidence/provenance.log`；无签名/链上锚定 |
| **M9** | ToolUniverse 表述如实（6） | 12 项全部 `liveExecutable:false`、`executionMode:"proxy"`；UI 显示 proxy；外部包未调用写入 Source/Status；未执行的亲和力/RDKit 数字移除 | **PASS 6/6** | `go test -v ./internal/tooluniverse`；`curl /api/v1/tooluniverse/tools` | `registry_test.go` 逐项断言；Python snippet 仅为模板 |
| **M10** | 清理与体积（6） | 删除 `apps/`、`proto/`、`plddt.gs`；无跟踪 `dist_*`/`bin`/`.exe`；源码工作树 **13,798,077 bytes**；LICENSE(MIT) + CHANGELOG 齐全 | **PASS 6/6** | `du -sb --exclude=.git --exclude=dist --exclude=evidence .`；`git ls-files | grep -E 'dist_|bin/|\\.exe$'` | `evidence/source_size.log`；六平台二进制只在 `dist/`，不入库 |

**P1 自评：100/100。** 评审若对“浏览器兼容性”“外部标签独立性”或“文档数字追溯粒度”采用更严格口径，可酌情扣分；这些限制已列在下方，不隐藏。

## 5.3 加分项

| ID | 项 | 实测 | 判定 |
|---|---|---|---|
| **B1** | ESM-1v/FoldX 真正交叉验证 | 未运行；没有外部模型相关性、n 或 p 值 | **0** |
| **B2** | 生物审计对抗套件 | 7 个对照：正常、镜像、噪声、缺段、拉伸肽键、移除 CB、局部 D-型；镜像 338 手性异常 / score 38.2，噪声 score 15.8，局部 D 型 6 个异常 | **+3** |
| **B3** | 第二物种/第二结构真实叠合 | 5DXL（*A. fumigatus* TPP）与 ZmRA3 的序列对应叠合和 US-align 对拍均通过；不是 ZmRA3 硬编码坐标 | **+3** |

加分合计 **+6**（上限 10）。

## 5.4 Holdout 基准明细（P0-4）

n=30；矩阵行是真实类别、列是预测类别，顺序均为 `Core / Catalytic / Decoupled / Moderate`：

```text
[[7, 0, 0, 0],
 [1, 6, 0, 1],
 [0, 0, 5, 2],
 [0, 4, 0, 4]]
```

| 类别 | support | TP | FP | FN | Precision | Recall | F1 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Core_Destabilizing | 7 | 7 | 1 | 0 | 0.8750 | 1.0000 | 0.9333 |
| Catalytic_Uncoupled | 8 | 6 | 4 | 2 | 0.6000 | 0.7500 | 0.6667 |
| Decoupled_Editing_Target | 7 | 5 | 0 | 2 | 1.0000 | 0.7143 | 0.8333 |
| Moderate_or_Neutral | 8 | 4 | 3 | 4 | 0.5714 | 0.5000 | 0.5333 |

- 四分类 Accuracy **73.33%**，Wilson 95% CI **[55.55%, 85.82%]**，Macro-F1 **0.7417**。
- 二分类（disruptive vs neutral）Accuracy **83.33%**，Wilson 95% CI **[66.44%, 92.66%]**，Macro-F1 **0.8238**，TP/FP/TN/FN = **16/2/9/3**。

| 二分类基线 | 规则 | Accuracy | Wilson 95% CI | Macro-F1 |
|---|---|---:|---:|---:|
| 多数类 | 恒预测 disruptive（19/30） | 63.33% | [45.51%, 78.13%] | 0.3878 |
| BLOSUM62 | score ≤ −1 → disruptive | 63.33% | [45.51%, 78.13%] | 0.6297 |
| Grantham | distance ≥100 → disruptive | 56.67% | [39.20%, 72.62%] | 0.5661 |
| ESM-2 8M | masked-marginal score <0 | 76.67% | [59.07%, 88.21%] | 0.7436 |
| MolStudio | 四分类映射到二分类 | 83.33% | [66.44%, 92.66%] | 0.8238 |

dev22/dev30 的 **100.0% / 1.000** 仅为 `train-fit`，不用于上述结论。逐突变预测、混淆计数和数据集 sha256 见 `evidence/benchmark_holdout.json`。

## 已知局限（必须与结论一起阅读）

1. **Holdout 标签不是直接实验。** 30 条中只有少数有旁系同源 TPP4 的直接证据转移；其余为 HAD motif、结构环境或保守替换推断。标签由机器辅助整理，**没有独立人类专家盲审**。因此 holdout 衡量的是“模型与这些文献/基序规则的一致性”，不是对 ZmRA3 真实效应的前瞻性实验预测。
2. **四分类统计功效有限。** 每类只有 7–8 条，4×4 矩阵中 Catalytic 与 Moderate 的误分类较多；每类 F1 没有单独置信区间。四分类只作附加信息，不能替代二分类结论。
3. **两个关键描述子不可复现为真实测量。** 保守度没有 MSA，只能标 estimated-legacy；T6P 坐标是旧前端参考点，不是有日志的 docking pose。口袋距离和模型输出因此带有继承的不确定性。
4. **决策模型仍是启发式代理。** ΔΔG、MJ、共识度和 uncertainty 不是 Rosetta/FoldX/MD 结果，也不是校准后的后验概率。未运行 FoldX、PROVEAN、SIFT 或 ESM-1v。已加入较小的 ESM-2 8M 零样本基线（76.67%），但其与 severity 的相关不显著（ρ=−0.3108，p=0.0946），不能替代 ESM-1v/FoldX 交叉验证。
5. **US-align 差异仍存在。** 本实现配对数比 US-align 少 11 对（4.47%），TM/RMSD 在验收容差内，但逐残基对应并非完全一致；没有复现 US-align 的全部片段搜索与精修策略。
6. **生物审计不是造假检测器。** 新增手性/噪声/缺段测试能识别若干镜像、随机几何和局部 D-型异常，但不能证明晶体结构真实、电子密度正确或模型无偏。`authenticityScore=100` 只表示当前规则未发现异常。
7. **存证不是签名或区块链。** 当前只有确定性输入哈希与 verify 端点；没有私钥签名、可信时间戳、透明日志或链上锚定。
8. **Pages 实际部署未在本地验证。** workflow 已配置并通过 YAML/步骤审查，但只有推送到 GitHub main 后才能确认 Actions 部署与公开 URL；本地不声称线上已发布。
9. **浏览器覆盖有限。** 已用 Chromium SwiftShader 验证 file://、WebGL、pLDDT attribute、来源浮层和主要按钮；未覆盖 Safari/Firefox、所有 MyGo WebView 与真实 GPU/驱动差异。
10. **干净 clone 的网络前提。** Go 模块依赖需由 `setup-go` 或可用模块代理提供；仓库本身不包含 Go module cache。外部测试数据已全部入库，运行测试不访问外网。

## 复核报告数字

随机抽查时，可直接运行：

```bash
# 叠合与 US-align
cd services/mol-core-go
go test -count=1 -v ./internal/geom -run 'TestSuperposeInvariance|TestSuperposeMatchesUSalignFixture'

# holdout 混淆矩阵、CI、基线
go test -count=1 -v ./internal/decision -run TestHoldoutDatasetAndReport
cat ../../evidence/benchmark_holdout.json

# 伪造 token
go test -count=1 -v ./cmd/server -run TestIDTokenForgeryRejectedAtHTTPCallback
cat ../../evidence/http_forged_id_tokens.txt

# 生物审计与对抗集
go test -count=1 -v ./internal/qc -run 'TestRunBioAuditRealZmRA3And5DXL|TestBioAuditAdversarialSyntheticStructures'
```

任何无法由上述命令或 `evidence/` 重现的数字，都应视为文档缺陷并删除，而不是补充解释性常数。
