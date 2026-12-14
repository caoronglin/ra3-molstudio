# 测试规范与基准协议（v13）

本文件取代早期把开发集拟合指标写成泛化成果的测试说明。所有“当前实测”均可用 `make verify` 复现。

## 1. 门禁

| 门禁 | 阈值/要求 | 实现 |
|---|---|---|
| 格式 | `gofmt -l` 输出为空 | `verify.sh` 第 1 步 |
| 静态检查 | `go vet ./...` 通过 | 第 2 步 |
| 竞态与覆盖 | `go test -race -count=1 -coverprofile` 通过 | 第 3 步 |
| apiserver 覆盖率 | ≥70% | 第 4 步，当前 75.1% |
| decision 覆盖率 | ≥90% | 第 4 步，当前 93.4% |
| geom 覆盖率 | ≥95% | 第 4 步，当前 95.2% |
| 全仓语句覆盖率 | ≥80% | 第 4 步，当前 82.8% |
| 叠合恒等 | RMSD ≤0.01 Å，TM 1±0.001 | `TestSuperposeInvariance` |
| N 端偏移 10 | RMSD ≤1.0 Å，alignedPairs ≥330 | 同上；实测 351 对 / 0.000 Å |
| 顺序打乱 | TM 差 ≤0.02 | 同上；实测差 0 |
| US-align | TM 差 ≤0.03，RMSD 差 ≤0.5 Å，配对数差 ≤5% | `TestSuperposeMatchesUSalignFixture` |
| 决策向量 | ≥60 条有效 + 非法输入；Go 与生成的 JS 快照逐字段一致 | `TestDecisionVectorsGoAndGeneratedJavaScriptMatch`；当前 100 有效 / 9 非法 / 7220 条全突变表 |
| OIDC | `alg:none`、错签名、错 `iss`、未知 `kid` 均拒绝 | `TestIDTokenRejectsForgedSignature` 与 HTTP 回调集成测试 |
| 请求体 | >1 MiB 返回 413；含 chunked | `TestBodyLimitAndCORS` |
| MCP 限流 | 低 burst 配置下超额返回 429 + Retry-After | `TestMCPInitializeListCallErrorsAndRateLimit` |
| 存证 | 同输入同 sha；篡改失败 | `TestSnapshotHashExcludesTimestampAndDetectsTampering` |
| 前端 | 三份产物 md5 相同；`https://` 与 CDN 计数为 0；重复构建无差异 | `verify.sh` 第 7 步 |
| 数据生成 | 重跑画像/Web 快照生成器无差异 | 第 8 步 |
| 体积 | 源码工作树（排除 `.git`、`dist`、`evidence`）≤30 MB；无跟踪二进制 | 第 10 步 |

禁止用 `t.Skip`、删除断言或放宽阈值让失败变绿。外部结构全部位于 `services/mol-core-go/testdata/` 或 `internal/apiserver/data/`；缺失文件必须 `t.Fatal`，不得静默跳过。测试不访问外网；`dbhub` 的上游代理测试使用内存 RoundTripper。

## 2. 基准划分

### 2.1 dev / train-fit

- `datasets/zmra3_mutation_benchmark_dev22.json`（22 条）
- `datasets/zmra3_mutation_benchmark_dev30.json`（30 条）

两者顶层均有：

```json
"split": "dev",
"usage": "train-fit / model-development only; in-sample metrics are not evidence of holdout generalization"
```

当前代码在 dev22 与 dev30 上均为 **Accuracy 100.0%、Macro-F1 1.000**（dev22 Spearman ρ=0.884；dev30 ρ=0.860）。这些数字只说明模型仍拟合开发标签，**不得写入“泛化准确率”或作为 holdout 结论**。早期文档中的不一致百分比已撤回，以测试日志为准：

```bash
cd services/mol-core-go
go test -v ./internal/decision -run 'TestDecisionModelDev22BenchmarkDataset|TestDecisionModelDev30BenchmarkDataset'
```

### 2.2 holdout

`datasets/zmra3_holdout_v1.json`：

- n=30；与 dev 无相同突变；
- 每条含 DOI/PMID、一句话证据、标签确定人、日期、先于模型分数固定标记；
- 至少 3 个中性/冲突案例（实际包含 6 个显式 `conflict_or_neutral` 记录及更多 neutral 记录）；
- 四类各 7–8 条，因此四分类只作附加信息，主终点为 disruptive vs neutral 二分类；
- 没有任何一条被声称为“直接 ZmRA3 实验验证”，除非证据字段明确说明；旁系同源转移与 motif 推断均显式标注。

标签协议：`datasets/holdout_label_protocol.md`。完整方法与逐类指标：`docs/METHODS.md` 第 6 节。机器可读结果：`evidence/benchmark_holdout.json`。

### 2.3 当前 holdout 结果

| 任务/方法 | Accuracy | Wilson 95% CI | Macro-F1 |
|---|---:|---:|---:|
| 四分类 MolStudio | 73.33% | [55.55%, 85.82%] | 0.7417 |
| 二分类 MolStudio | 83.33% | [66.44%, 92.66%] | 0.8238 |
| 多数类基线 | 63.33% | [45.51%, 78.13%] | 0.3878 |
| BLOSUM62 ≤−1 | 63.33% | [45.51%, 78.13%] | 0.6297 |
| Grantham ≥100 | 56.67% | [39.20%, 72.62%] | 0.5661 |
| ESM-2 masked-marginal <0 | 76.67% | [59.07%, 88.21%] | 0.7436 |

Holdout 不设“必须达到高准确率”的通过阈值；门禁是**数据与报告完整、计算可复现、不利结果不得隐藏**。

## 3. 必测 HTTP 行为

`internal/apiserver/server_test.go` 覆盖：

- 路由存在性：UI、docs、health、manifest、PDB、全部主要计算端点与 MCP；
- 400：非法 JSON、非法突变、非法叠合输入、缺失口袋中心/残基名；
- 401：受保护项目、snapshot 写接口、`/mcp` 无会话；
- 403：未授权项目访问、关闭的 sandbox 登录、非法 CORS preflight；
- 413：Content-Length 与 chunked 超限；
- 429：MCP token bucket 超额；
- 500：显式测试路由；
- `/mcp` 的 `initialize`、`tools/list`、`tools/call`、未知工具、未知方法、非法 JSON-RPC；
- CORS 允许来源、`file://` 的 `Origin: null` 与拒绝来源；
- 响应中的计算函数、输入 sha256、版本和时间戳头。

## 4. 生物审计回归

`TestRunBioAuditRealZmRA3And5DXL` 同时读取内置 ZmRA3 与 `testdata/5DXL.pdb`。ZmRA3 的当前口径保持：

```text
361 residues
Rama favored 96.1% (allowed 3.6%, outlier 0.3%)
peptide bond mean 1.335 Å
Cα continuity mean 3.835 Å, chain breaks 0
HAD Motif I DYDGT 108–112: D108–D110 6.52 Å
HAD Motif III K278: D108–K278 9.35 Å
HAD Motif IV GDDRTD 303–308: D108–D304 7.54 Å
authenticityScore 100.0
```

这些是几何规则分数，不是实验真实性的概率。新增对抗套件可识别若干镜像、随机噪声、缺段、拉伸肽键和局部 D-型异常，但不能证明电子密度或实验真实性。

## 5. CI 与 Pages

`.github/workflows/ci-and-pages.yml`：

- Go 版本固定为 `1.27.x`，与 `go.mod` 的 `go 1.27.3` 同一 minor；
- 执行 `make verify` 并上传 evidence 与六平台二进制；
- `push main` 且 verify 成功后，经 `actions/configure-pages`、`upload-pages-artifact`、`deploy-pages` 发布 `docs/`；
- PR 不执行 Pages 部署。

Pages URL：<https://caoronglin.github.io/ra3-molstudio/>。

## 6. 人工抽查

```bash
# 断网打开 docs/index.html：3D 应可旋转（需 WebGL），pLDDT 着色可用；
# 未载入离线快照前，分析数值应为 — 或明确“不可用”。
# 点击任意面板旁“来源”：函数名、输入 sha256、版本、UTC 时间、离线标记齐全。
# 伪造 alg:none / 错签名 / 错 iss：HTTP 回调均为 401。
```

无 WebGL 的 CI/无头环境会显示明确的“WebGL 不可用”提示，其余面板仍可操作；这不等同于人工验证了真实 GPU 渲染。
