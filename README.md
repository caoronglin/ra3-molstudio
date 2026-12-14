# RA3·MolStudio — 可复现结构分析工作台

当前版本：**13.0.0**（唯一真源：[`VERSION`](VERSION)）。

零 CGO 的 Go 结构生物学工作台，围绕玉米 **RAMOSA3 / ZmRA3（UniProt `Q1W5S8`，361 aa）** 的真实 AlphaFold 模型提供 3D 展示、PyMOL/ChimeraX 命令导出、立体化学审计、突变决策、DMS、MCP 与可复验存证。本版本只处理**可信度、可复现性与工程门禁**，没有增加新物种、新页面或新可视化类型。

> **先读不利结果**：Holdout 的四分类准确率为 **73.3%**（Wilson 95% CI **55.6%–85.8%**），二分类准确率为 **83.3%**（**66.4%–92.7%**）。多数类、BLOSUM62、Grantham 与 ESM-2 零样本基线分别为 **63.3% / 63.3% / 56.7% / 76.7%**。这些结果来自 `evidence/benchmark_holdout.json`，不是“全对”的演示集。大多数 holdout 标签是文献/基序推断，并非 ZmRA3 定点实验；详见 [`ACCEPTANCE.md`](ACCEPTANCE.md) 的「已知局限」。

## 一条命令复现

```bash
git clone <repo> ra3-molstudio
cd ra3-molstudio
make verify          # 或 bash verify.sh
```

`make verify` 依次执行：

1. `gofmt -l`（必须为空）与 `go vet`
2. `go test -race -cover ./...`
3. 覆盖率门禁：`apiserver ≥70%`、`decision ≥90%`、`geom ≥95%`、全仓 `≥80%`
4. 叠合三条不变性与 US-align fixture 对拍
5. Holdout 混淆矩阵、Wilson CI、三类基线与 Go/JS 决策向量对拍
6. 伪造 ID Token 的直接验证与 HTTP 401 记录
7. 六个零 CGO 平台构建（Linux/macOS/Windows × amd64/arm64）
8. 前端四份产物同源、幂等、md5 一致、零 CDN / 零字面 `https://`
9. 结构画像与 Web 快照生成器幂等
10. 旧版本号、硬编码数值 toast、面板预填数字与源码体积门禁

所有原始输出写入 [`evidence/`](evidence/)，汇总见 `evidence/verify_summary.txt`。退出码 `0` 才表示通过。

## 启动

```bash
cd services/mol-core-go

# 桌面端（无显示环境会无法打开原生窗口，属预期）
go run ./cmd/desktop

# 安全默认：未配置外部 OIDC、也未显式开启 sandbox 时，
# /mcp、项目写接口和 snapshot 写接口要求会话；只读计算接口匿名。
go run ./cmd/server -addr 127.0.0.1:8080

# 仅在 loopback 上显式开启 sandbox 登录（默认关闭；非 loopback 会拒绝启动）
go run ./cmd/server -addr 127.0.0.1:8080 -enable-sandbox
```

外部 OIDC 使用 `-oidc-issuer`、`-oidc-client-id`、`-oidc-client-secret`、`-oidc-redirect-uri`；ID Token 必须通过 JWKS 的 RS256/ES256 签名、`kid`、`iss`、`aud`、`exp` 与 `nonce` 校验。会话 Cookie 为 HttpOnly；`-secure-cookie` 或 HTTPS 请求会加 `Secure`。完整匿名白名单与写接口策略见 [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md)。

## 离线工作台

直接双击 [`docs/index.html`](docs/index.html)：

- Three.js、Lucide、Tailwind 浏览器运行时、ZmRA3 Cα/pLDDT/序列、T6P 参考坐标和全部决策快照均已内联；没有 CDN 或外网字体依赖。
- 3D 卡通、pLDDT 配色、IDR/HAD/Motif/NLS 高亮、配体、接触图与 PyMOL 命令栏保留。
- 后端不可用时，分析面板初始显示 `—`，**不会**用未声明的保守度、pLDDT 或蛋白质心等默认值伪造结果。点击顶部「载入随包离线快照」后才显示 Q1W5S8 的预计算审计/成药性数值，并明确标记为离线快照。
- 每次主动突变查询可使用 Go 生成的离线决策表；每个数值面板旁的「来源」显示函数、输入 sha256、版本、UTC 封存时间和是否离线。
- 非 Q1W5S8 结构缺少保守度、pLDDT 或经确认的口袋中心时，决策/成药性面板显式不可用。

GitHub Pages（main 分支由 CI 自动部署）：<https://caoronglin.github.io/ra3-molstudio/>

## 结构叠合

对应关系先于刚体拟合：

- 有序列时：全局 Needleman–Wunsch / BLOSUM62，gap open `-11`、extend `-1`；
- 无序列时：有序偏移搜索 + 刚体不变的距离指纹，避免按数组下标强行配对；
- 四轮 `4.5 Å` 近邻精修 + TM-align 风格距离矩阵 DP；
- 报告 `alignedPairs`、`coverage`、`rmsdAng`、`tmNormMax`、`tmNormMin`、`tmByTarget`、`tmByMobile`、GDT-TS 与逐对距离。

ZmRA3 ↔ 5DXL 的本次结果为 **235 对、RMSD 4.57 Å、TM(target) 0.6585、TM(mobile) 0.5163**；固定 US-align 20261019 输出为 **246 对、4.64 Å、0.66330、0.52175**。原始 fixture：`services/mol-core-go/testdata/usalign_zmra3_5dxl.txt`。该结果取代旧文案中的固定展示值；旧数字已撤回。

## 数据与基准

- 22 条与 30 条旧基准已明确标为 **`split: dev` / train-fit**；其上的 100% Accuracy / 1.000 Macro-F1 **不用于结论**。
- 新留出集：[`datasets/zmra3_holdout_v1.json`](datasets/zmra3_holdout_v1.json)，n=30，逐条包含 DOI/PMID、证据摘要、标签确定人/日期和模型分数生成前固定标记。
- 四分类混淆矩阵、每类 P/R/F1、Wilson 95% CI 和四个基线（含 ESM-2）见 [`evidence/benchmark_holdout.json`](evidence/benchmark_holdout.json) 与 [`docs/METHODS.md`](docs/METHODS.md)。
- 保守度列**没有可复现 MSA**，已降级为 `estimated-legacy`；T6P 坐标是旧前端参考点，**不是已对接 pose**。详见 [`docs/DATA_PROVENANCE.md`](docs/DATA_PROVENANCE.md)。

## 文档

- [`ACCEPTANCE.md`](ACCEPTANCE.md)：逐条验收实测、复现命令与已知局限
- [`EVIDENCE.md`](EVIDENCE.md)：15 条审计信号的前后对比与处置
- [`docs/METHODS.md`](docs/METHODS.md)：叠合、决策、统计与基准设计
- [`docs/DATA_PROVENANCE.md`](docs/DATA_PROVENANCE.md)：输入 sha256、生成命令和算法口径
- [`docs/TEST_SPEC_AND_BENCHMARK.md`](docs/TEST_SPEC_AND_BENCHMARK.md)：测试门禁与基准协议
- [`docs/USER_GUIDE.md`](docs/USER_GUIDE.md)：启动、鉴权、匿名白名单、离线与 MCP
- [`CHANGELOG.md`](CHANGELOG.md)：v9 → v13，含被更正的公开数字

## 发布

```bash
make release   # 六平台二进制写入 dist/（不入库），并生成 ≤30 MB 的源码 zip
```

二进制走 GitHub Release；仓库不提交 `dist_*`、`bin/`、`.exe` 或大型构建产物。
