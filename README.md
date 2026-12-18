# RA3·MolStudio

<p align="center">
  <img src="assets/brand/molstudio-og-banner.jpg" alt="RA3·MolStudio — 可复现结构分析工作台 / a reproducible structural analysis workbench" width="760">
</p>

<p align="center">
  <a href="https://caoronglin.github.io/ra3-molstudio/"><b>在线工作台 Live workbench</b></a> ·
  <a href="https://github.com/caoronglin/ra3-molstudio/releases">发布版本 Releases</a> ·
  <a href="#zh">简体中文</a> ·
  <a href="#english">English</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/version-13.0.0-1677ff" alt="Version 13.0.0">
  <img src="https://img.shields.io/badge/Go-1.27.3-00ADD8?logo=go&logoColor=white" alt="Go 1.27.3">
  <img src="https://img.shields.io/badge/license-MIT-52c41a" alt="MIT License">
  <img src="https://img.shields.io/badge/make%20verify-11%2F11%20PASS-52c41a" alt="make verify 11/11 PASS">
  <img src="https://img.shields.io/badge/offline-single--file-722ed1" alt="Offline single file">
</p>

## 界面预览 · Screenshots

<p align="center">
  <img src="mygo_gui_preview.png" alt="MolStudio 桌面端启动器 / desktop launcher" width="720">
</p>
<p align="center"><sub>桌面端启动器（MyGo GPU） / Desktop launcher (MyGo GPU)</sub></p>

<p align="center">
  <img src="assets/screenshots/mobile_01_home_390.png" width="195" alt="移动端主页 / Mobile home">
  <img src="assets/screenshots/mobile_02_mutation_sheet_390.png" width="195" alt="移动端突变决策面板 / Mutation decision sheet">
  <img src="assets/screenshots/mobile_03_structure_sheet_390.png" width="195" alt="移动端结构信息面板 / Structure information sheet">
  <img src="assets/screenshots/mobile_04_qc_sheet_390.png" width="195" alt="移动端质控审计面板 / QC audit sheet">
</p>
<p align="center"><sub>移动端 390×844（2× 实测）从左到右：主页 · 突变决策 · 结构信息 · 质控审计<br>Mobile 390×844 (2× capture), left to right: Home · Mutation · Structure · QC audit</sub></p>

## 品牌资产 · Brand Assets

<p align="center">
  <img src="assets/brand/molstudio-icon-192.png" width="96" alt="MolStudio app icon">
  &nbsp;&nbsp;
  <img src="assets/brand/molstudio-splash-art.jpg" width="280" alt="MolStudio splash art">
  &nbsp;&nbsp;
  <img src="assets/brand/tooluniverse-ai-icon-128.png" width="96" alt="ToolUniverse AI icon">
</p>

- 唯一真源：`assets/brand/`，包含应用图标、OG / 分享横幅、启动图、ToolUniverse 集成标识及 2048 / 2720 原图。
- 已投入使用：在线工作台与文档页头部内联 favicon / Apple Touch Icon，`docs/site.webmanifest` PWA 清单，OG / Twitter 分享卡片，以及本 README；详见 [`assets/brand/README.md`](assets/brand/README.md)。

---

<a id="zh"></a>

## 简体中文

**RA3·MolStudio** 是围绕玉米 **RAMOSA3 / ZmRA3**（UniProt [`Q1W5S8`](https://www.uniprot.org/uniprotkb/Q1W5S8)，361 aa）真实 AlphaFold 模型构建的零 CGO Go 结构生物学工作台：3D 展示、PyMOL / ChimeraX 命令导出、立体化学审计、突变决策、DMS、MCP 与可复验存证。当前版本 **13.0.0**（唯一真源：[`VERSION`](VERSION)）。本版本聚焦可信度、可复现性与工程门禁，不新增物种、页面或可视化类型。

### 关键特性

- **单文件离线工作台**：[`docs/index.html`](docs/index.html) 内联 Three.js、Lucide、Tailwind 运行时、ZmRA3 Cα/pLDDT/序列、T6P 参考坐标与全部决策快照，零 CDN、零外网字体依赖。
- **对应关系先于拟合的叠合**：全局 Needleman–Wunsch / BLOSUM62 建对应，Kabsch 刚体拟合，`4.5 Å` 近邻精修，再以 TM-align 风格距离矩阵 DP 复核；无序列时用有序偏移搜索 + 刚体不变的距离指纹。
- **真实立体化学审计与突变决策**：L-手性检查、Cα-LDDT、空间位阻 / omega 审计、几何口袋检测与 v13.2 生物物理决策引擎；支持 HTTP / ONNX ESM-2 评分器。
- **可溯源**：每个数值面板的「来源」给出函数、输入 sha256、版本、UTC 封存时间与离线标记；provenance 快照哈希不含时间戳。
- **安全默认**：OIDC 使用 JWKS 校验 RS256/ES256 签名，并校验 `kid`、`iss`、`aud`、`exp`、`nonce`；sandbox 登录默认关闭且仅允许 loopback；匿名只读白名单见 [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md)。
- **一条命令复验**：`make verify` 串联 11 道门禁，全部通过才算可复现。

### 先读不利结果

> **Holdout 四分类准确率 73.3%**（Wilson 95% CI **55.6%–85.8%**），**二分类准确率 83.3%**（**66.4%–92.7%**）。多数类、BLOSUM62、Grantham 与 ESM-2 零样本基线分别为 **63.3% / 63.3% / 56.7% / 76.7%**。这些结果来自 [`evidence/benchmark_holdout.json`](evidence/benchmark_holdout.json)，不是“全对”的演示集；大多数 holdout 标签是文献 / 基序推断，并非 ZmRA3 定点实验。完整局限见 [`ACCEPTANCE.md`](ACCEPTANCE.md)。

### 一条命令复现

```bash
git clone https://github.com/caoronglin/ra3-molstudio
cd ra3-molstudio
make verify          # 或 bash verify.sh
```

`make verify` 依次执行：

1. `gofmt -l`（必须为空）与 `go vet`
2. `go test -race -cover ./...`
3. 覆盖率门禁：`apiserver ≥70%`、`decision ≥90%`、`geom ≥95%`、全仓 `≥80%`
4. 叠合三条不变性与 US-align fixture 对拍
5. Holdout 混淆矩阵、Wilson CI、三类基线与 Go/JS 决策向量对拍
6. 伪造 ID Token 的直接验证、HTTP 拒绝记录与优雅停机
7. 六个零 CGO 平台构建（Linux / macOS / Windows × amd64 / arm64）
8. 前端四份产物同源、幂等、md5 一致、零 CDN / 零字面 `https://`
9. 数据画像与 Web 快照生成器幂等
10. 旧版本号、硬编码数值 toast、面板预填数字与源码体积门禁

所有原始输出写入 [`evidence/`](evidence/)，汇总见 [`evidence/verify_summary.txt`](evidence/verify_summary.txt)。退出码 `0` 才表示通过。

### 快速开始

```bash
cd services/mol-core-go

# 桌面端（无显示环境无法打开原生窗口，属预期）
go run ./cmd/desktop

# 服务端：安全默认
go run ./cmd/server -addr 127.0.0.1:8080

# 仅在 loopback 上显式开启 sandbox 登录（默认关闭；非 loopback 拒绝启动）
go run ./cmd/server -addr 127.0.0.1:8080 -enable-sandbox
```

- 外部 OIDC 参数：`-oidc-issuer`、`-oidc-client-id`、`-oidc-client-secret`、`-oidc-redirect-uri`。ID Token 必须通过 JWKS 的 RS256/ES256 签名、`kid`、`iss`、`aud`、`exp` 与 `nonce` 校验。
- 未配置外部 OIDC 且未显式开启 sandbox 时，`/mcp`、项目写接口与 snapshot 写接口要求会话；只读计算接口匿名可用。完整白名单与策略见 [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md)。
- 会话 Cookie 为 HttpOnly；`-secure-cookie` 或 HTTPS 请求会附加 `Secure`。

**离线工作台**：直接双击 [`docs/index.html`](docs/index.html)。后端不可用时，分析面板初始显示 `—`，不会伪造保守度、pLDDT 或口袋中心；点击顶部「载入随包离线快照」后才显示 Q1W5S8 的预计算数值，并明确标记为离线快照。非 Q1W5S8 结构缺少必要数据时，相关决策 / 成药性面板显式不可用。

GitHub Pages（`main` 分支由 CI 自动部署）：<https://caoronglin.github.io/ra3-molstudio/>

### 结构叠合

- 有序列：全局 Needleman–Wunsch / BLOSUM62，gap open `-11`、extend `-1`。
- 无序列：有序偏移搜索 + 刚体不变的距离指纹，避免按数组下标强行配对。
- 四轮 `4.5 Å` 近邻精修 + TM-align 风格距离矩阵 DP。
- 报告 `alignedPairs`、`coverage`、`rmsdAng`、`tmNormMax`、`tmNormMin`、`tmByTarget`、`tmByMobile`、GDT-TS 与逐对距离。

ZmRA3 ↔ 5DXL 本次结果：**235 对、RMSD 4.57 Å、TM(target) 0.6585、TM(mobile) 0.5163**；固定 US-align fixture 为 **246 对、4.64 Å、0.66330、0.52175**。原始 fixture：[`services/mol-core-go/testdata/usalign_zmra3_5dxl.txt`](services/mol-core-go/testdata/usalign_zmra3_5dxl.txt)。该结果取代旧文案中的固定展示值。

### 数据与基准

- 旧 22 条 / 30 条基准明确标记为 **`split: dev` / train-fit**，其上的 100% Accuracy / 1.000 Macro-F1 **不用于结论**。
- 新留出集：[`datasets/zmra3_holdout_v1.json`](datasets/zmra3_holdout_v1.json)，n=30；逐条包含 DOI/PMID、证据摘要、标签确定人/日期与模型分数生成前固定标记。
- 四分类混淆矩阵、每类 P/R/F1、Wilson 95% CI 与四个基线（含 ESM-2）见 [`evidence/benchmark_holdout.json`](evidence/benchmark_holdout.json) 与 [`docs/METHODS.md`](docs/METHODS.md)。
- 保守度列**没有可复现 MSA**，降级为 `estimated-legacy`；T6P 坐标是旧前端参考点，**不是已对接 pose**。详见 [`docs/DATA_PROVENANCE.md`](docs/DATA_PROVENANCE.md)。

### 文档

- [`ACCEPTANCE.md`](ACCEPTANCE.md)：逐条验收实测、复现命令与已知局限
- [`EVIDENCE.md`](EVIDENCE.md)：15 条审计信号的前后对比与处置
- [`docs/METHODS.md`](docs/METHODS.md)：叠合、决策、统计与基准设计
- [`docs/DATA_PROVENANCE.md`](docs/DATA_PROVENANCE.md)：输入 sha256、生成命令和算法口径
- [`docs/TEST_SPEC_AND_BENCHMARK.md`](docs/TEST_SPEC_AND_BENCHMARK.md)：测试门禁与基准协议
- [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md)：启动、鉴权、匿名白名单、离线与 MCP
- [`CHANGELOG.md`](CHANGELOG.md)：v9 → v13 公开数字更正记录

### 发布

```bash
make release   # 六平台二进制写入 dist/（不入库），并生成 ≤30 MB 的源码 zip
```

二进制走 GitHub Releases；推送 `v*` 标签（或手动触发 `Release` 工作流）由 CI 复验并创建 / 更新 Release，上传六平台二进制、源码 zip 与 `SHA256SUMS`。仓库不提交 `dist_*`、`bin/`、`.exe` 或大型构建产物。

### 许可

[MIT](LICENSE) © 2024–2026 MolStudio contributors。

---

<a id="english"></a>

## English

**RA3·MolStudio** is a zero-CGO Go structural-biology workbench built around the real AlphaFold model of maize **RAMOSA3 / ZmRA3** (UniProt [`Q1W5S8`](https://www.uniprot.org/uniprotkb/Q1W5S8), 361 aa): 3D viewing, PyMOL / ChimeraX command export, stereochemistry audits, mutation decisions, DMS, MCP and verifiable provenance. Current version **13.0.0** (single source of truth: [`VERSION`](VERSION)). This release focuses on credibility, reproducibility and engineering gates; it adds no new species, pages or visualization types.

### Highlights

- **Single-file offline workbench**: [`docs/index.html`](docs/index.html) inlines the Three.js, Lucide and Tailwind runtimes, ZmRA3 Cα/pLDDT/sequence data, T6P reference coordinates and all decision snapshots. No CDN and no external font dependency.
- **Correspondence-first superposition**: global Needleman–Wunsch / BLOSUM62 correspondence, Kabsch rigid-body fit, `4.5 Å` neighbourhood refinement, then TM-align-style distance-matrix DP; sequence-free inputs use ordered offset search plus a rigid-invariant distance fingerprint.
- **Real stereochemistry audits and mutation decisions**: L-chirality checks, Cα-LDDT, steric-clash / omega audits, geometry-based pocket detection and the v13.2 biophysical decision engine; optional HTTP / ONNX ESM-2 scorer adapters.
- **Provenance**: every numeric panel's "source" button reports function, input sha256, version, UTC seal time and offline flag; provenance snapshot hashes exclude timestamps.
- **Secure defaults**: OIDC verifies RS256/ES256 signatures through JWKS, including `kid`, `iss`, `aud`, `exp` and `nonce`; sandbox login is off by default and loopback-only; see [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md) for the anonymous read-only whitelist.
- **One-command verification**: `make verify` chains 11 gates; exit code `0` means reproducible.

### Read the negative results first

> **Holdout 4-class accuracy is 73.3%** (Wilson 95% CI **55.6%–85.8%**) and **binary accuracy is 83.3%** (**66.4%–92.7%**). Majority-class, BLOSUM62, Grantham and ESM-2 zero-shot baselines score **63.3% / 63.3% / 56.7% / 76.7%** respectively. These figures come from [`evidence/benchmark_holdout.json`](evidence/benchmark_holdout.json), not from a "perfect" demo set; most holdout labels are literature / motif inference rather than site-directed ZmRA3 experiments. Full limitations are in [`ACCEPTANCE.md`](ACCEPTANCE.md).

### Reproduce in one command

```bash
git clone https://github.com/caoronglin/ra3-molstudio
cd ra3-molstudio
make verify          # or bash verify.sh
```

`make verify` runs, in order:

1. `gofmt -l` (must be empty) and `go vet`
2. `go test -race -cover ./...`
3. Coverage gates: `apiserver ≥70%`, `decision ≥90%`, `geom ≥95%`, repo total `≥80%`
4. Three superposition invariants and US-align fixture parity
5. Holdout confusion matrix, Wilson CI, three baselines and Go/JS decision-vector parity
6. Forged ID-token direct checks, HTTP rejection records and graceful shutdown
7. Six zero-CGO platform builds (Linux / macOS / Windows × amd64 / arm64)
8. Four identical, idempotent frontend outputs; zero CDN / zero literal `https://`
9. Structure-profile and web-snapshot generator idempotence
10. Old-version, hardcoded-toast, prefilled-panel and source-size gates

Raw outputs go to [`evidence/`](evidence/); the summary is [`evidence/verify_summary.txt`](evidence/verify_summary.txt).

### Quick start

```bash
cd services/mol-core-go

# Desktop app (headless environments cannot open a native window)
go run ./cmd/desktop

# Server: secure defaults
go run ./cmd/server -addr 127.0.0.1:8080

# Sandbox login: loopback only and off by default
go run ./cmd/server -addr 127.0.0.1:8080 -enable-sandbox
```

- External OIDC flags: `-oidc-issuer`, `-oidc-client-id`, `-oidc-client-secret`, `-oidc-redirect-uri`. ID tokens must pass JWKS RS256/ES256 signature, `kid`, `iss`, `aud`, `exp` and `nonce` checks.
- Without external OIDC or explicit sandbox mode, `/mcp`, project write endpoints and snapshot write endpoints require a session; read-only compute endpoints remain anonymous. See [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md) for the full whitelist.
- The session cookie is HttpOnly; `-secure-cookie` or HTTPS requests add `Secure`.

**Offline workbench**: open [`docs/index.html`](docs/index.html) directly. When the backend is unavailable, analysis panels show `—` instead of fabricated conservation, pLDDT or pocket centres; click "load bundled offline snapshot" to display precomputed Q1W5S8 values explicitly marked as offline. Non-Q1W5S8 structures without required inputs show explicit unavailable states.

GitHub Pages (deployed from `main` by CI): <https://caoronglin.github.io/ra3-molstudio/>

### Structural superposition

- With sequences: global Needleman–Wunsch / BLOSUM62, gap open `-11`, extend `-1`.
- Without sequences: ordered offset search plus a rigid-invariant distance fingerprint, avoiding forced index pairing.
- Four rounds of `4.5 Å` neighbourhood refinement, then TM-align-style distance-matrix DP.
- Reports `alignedPairs`, `coverage`, `rmsdAng`, `tmNormMax`, `tmNormMin`, `tmByTarget`, `tmByMobile`, GDT-TS and per-pair distances.

This run of ZmRA3 ↔ 5DXL: **235 pairs, RMSD 4.57 Å, TM(target) 0.6585, TM(mobile) 0.5163**; the fixed US-align fixture reports **246 pairs, 4.64 Å, 0.66330, 0.52175**. Raw fixture: [`services/mol-core-go/testdata/usalign_zmra3_5dxl.txt`](services/mol-core-go/testdata/usalign_zmra3_5dxl.txt). These values supersede the earlier hard-coded demo text.

### Data and benchmarks

- The old 22- and 30-entry benchmarks are explicitly marked **`split: dev` / train-fit**; their 100% Accuracy / 1.000 Macro-F1 **must not be used as conclusions**.
- New holdout set: [`datasets/zmra3_holdout_v1.json`](datasets/zmra3_holdout_v1.json), n=30; each entry lists DOI/PMID, evidence summary, label determiner/date and the before-scores fixed marker.
- Four-class confusion matrix, per-class P/R/F1, Wilson 95% CI and four baselines (including ESM-2) are in [`evidence/benchmark_holdout.json`](evidence/benchmark_holdout.json) and [`docs/METHODS.md`](docs/METHODS.md).
- The conservation column has **no reproducible MSA** and is downgraded to `estimated-legacy`; T6P coordinates are legacy frontend reference points, **not a docked pose**. See [`docs/DATA_PROVENANCE.md`](docs/DATA_PROVENANCE.md).

### Documentation

- [`ACCEPTANCE.md`](ACCEPTANCE.md): item-by-item verification evidence, reproduction commands and known limitations
- [`EVIDENCE.md`](EVIDENCE.md): before/after for 15 audit signals and their disposition
- [`docs/METHODS.md`](docs/METHODS.md): superposition, decision model, statistics and benchmark design
- [`docs/DATA_PROVENANCE.md`](docs/DATA_PROVENANCE.md): input sha256, generation commands and algorithm definitions
- [`docs/TEST_SPEC_AND_BENCHMARK.md`](docs/TEST_SPEC_AND_BENCHMARK.md): test gates and benchmark protocol
- [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md): startup, auth, anonymous whitelist, offline mode and MCP
- [`CHANGELOG.md`](CHANGELOG.md): public number corrections from v9 to v13

### Release

```bash
make release   # six-platform binaries into dist/ (not committed) + source zip ≤30 MB
```

Binaries are distributed through GitHub Releases. Pushing a `v*` tag (or manually triggering the `Release` workflow) verifies and creates or updates the Release with the six-platform binaries, source zip and `SHA256SUMS`. The repository does not commit `dist_*`, `bin/`, `.exe` or large build artifacts.

### License

[MIT](LICENSE) © 2024–2026 MolStudio contributors.
