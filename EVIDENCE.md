# 审计证据：15 条已知信号的逐条处置

基准：`ra3-molstudio@577ecf0`。处置版本：v13.0.0。本文保留原信号与不利结果，只追加实测和修复说明，不删除历史问题。

复现总入口：`make verify`（日志在 `evidence/`）。下表“后”的数字均来自本次运行。

| ID | 原现象（前） | 处置 | 后实测/证据 |
|---|---|---|---|
| **S1** | Kabsch 按钮固定 toast `RMSD 2.18 Å · TM 0.842`；成药性预填 `78.3` | 清除固定 toast、预填值和默认常数；面板初始 `—`，带 `data-source` 与「来源」浮层；实时 API 带函数/输入 sha256/版本/时间头；离线值必须显式载入快照 | 浏览器实测初始 `alRmsd/drScore/qcRama/bpMW/mDDG` 全为 `—`；5 个来源均有函数名与 sha256。`evidence/browser_offline_check.json`、`evidence/web_build.log` |
| **S2** | 按数组下标配对；N 端错开 10 残基时 RMSD 18.02 Å、TM 0.169；打乱顺序后 TM 0.09 | 改为 NW/BLOSUM62 对应 + 偏移/距离指纹 + 4.5 Å 迭代近邻 + 结构 DP；不再按下标硬配 | 恒等 361 对 / **0.0000 Å / TM 1.000000**；N 端截 10 后 **351 对 / 0.0000 Å**；随机打乱 **361 对 / TM 1.0000，ΔTM=0**。`evidence/superpose_invariance.log` |
| **S3** | ZmRA3↔5DXL 报 RMSD 29.00 Å / TM 0.093 / GDT 0.001，UI/README 却写 2.18 Å | 用同一对应优先算法重算并撤回旧展示值；5DXL PDB 与 US-align 原始输出入库 | MolStudio **235 对 / 4.57 Å / TM(target) 0.6585 / TM(mobile) 0.5163 / GDT 0.540**；US-align **246 对 / 4.64 Å / 0.66330 / 0.52175**；配对数差 4.47%。`evidence/usalign_zmra3_5dxl.txt`、`evidence/superpose_invariance.log` |
| **S4** | 测试实测 Accuracy 100.0% / Macro-F1 1.000，README/报告却写 95.5% / 0.935 | 删除无证据的旧公开数字；dev 测试日志明确 `TRAIN-FIT, not for holdout conclusions`；新增 holdout 报告 | dev22 与 dev30 均 **100.0% / 1.000（仅 train-fit）**；holdout 四分类 **73.33% / macro-F1 0.7417**，二分类 **83.33% / macro-F1 0.8238**。`evidence/benchmark_holdout.log/.json` |
| **S5** | 22 条标签与模型阈值同轮调参，无留出、CI、基线 | 22/30 条改名 dev22/dev30 并标 `split:dev`；新增 n=30 外部 holdout、DOI/PMID、标签确定人/日期、盲于分数声明、6 个显式冲突/中性案例；Wilson CI + 3 基线 + 4×4 矩阵 | `datasets/zmra3_holdout_v1.json`、`datasets/holdout_label_protocol.md`、`docs/METHODS.md` §6；多数类 **63.33%**、BLOSUM62 **63.33%**、Grantham **56.67%**、ESM-2 **76.67%**（ρ=−0.3108，p=0.0946）。局限：多数标签仍为 motif/推断，非直接 ZmRA3 实验，也无独立人类复核 |
| **S6** | 只 base64 解 JWT payload，不验签/不校验 iss；自签 token 可换会话 | 实现 JWKS RSA/P-256、RS256/ES256、`alg`/`kid`/`iss`/`aud`/`exp`/`nonce` 校验与 kid 轮换；ExchangeCode 强制使用验证器 | `alg:none`、错签名、错 iss、错 aud、未知 kid 全部拒绝；HTTP callback 四种均 **401**，合法对照 **302**。`evidence/oidc_forged_signature.log`、`evidence/http_forged_id_tokens.txt`、`evidence/oidc_forged_http.log` |
| **S7** | 裸 `ListenAndServe`、无超时/体积限制/优雅退出；CORS `*`；`/mcp` 与写接口无鉴权 | 1 MiB MaxBytesReader、413、四超时、SIGTERM Shutdown、MCP 20 rps/burst40、显式 CORS allowlist、会话策略、Secure Cookie、sandbox 默认关闭且 loopback-only、dev-login 不回传 token | 2 MiB Content-Length 与 chunked 均 **413**；超额 MCP **429 + Retry-After**；受保护 `/mcp`/项目/snapshot 无会话 **401**；在途请求测试 **134 ms 完成 shutdown，请求 200**。`evidence/go_test_race.log`、`evidence/graceful_shutdown.log` |
| **S8** | 5DXL 测试读仓库外五级路径，缺失时静默跳过 | 5DXL 提交到 `services/mol-core-go/testdata/`；缺失文件 `t.Fatal`；同时断言残基数与 Rama | 5DXL **272 残基 / Rama favored 98.4% / peptide 1.330 Å**；ZmRA3 审计数值保持。`evidence/bio_audit.log` |
| **S9** | apiserver 与 provenance 覆盖率 0 | 新增路由/错误分支/MCP/认证/限流/存证测试；全仓补边界测试 | apiserver **75.1%**、decision **93.4%**、geom **95.2%**、provenance **88.6%**、全仓 **82.8%**。`evidence/coverage_packages.log`、`evidence/coverage.txt` |
| **S10** | 三个相同 HTML 依赖三个 CDN；Go/JS 双实现无对拍 | 建立 `web/` 单源与 Go 构建；Three/Lucide/Tailwind 内联；删除 JS 决策公式，改由 Go 生成 gzip 决策表；109 条向量校验 | 四份 HTML md5 **`0fb4e9697d248acc9336b5770dbcb474`**；`https://` 计数 **0**、CDN 计数 **0**；100 有效 + 9 非法向量、7220 个突变条目一致；file:// + SwiftShader 实测 WebGL canvas 与 pLDDT color attribute。`evidence/web_build.log`、`evidence/browser_offline_check.json` |
| **S11** | 非 Zm 结构用质心当口袋中心、`cons=0.72`、`plddt=85` 静默代入 | 删除默认；非 Q1W5S8 决策与无确认口袋中心的成药性显式不可用；`evaluate-any` 要求三个描述子；pLDDT 缺失时 `confidenceAvailable=false`；MCP/PyRosetta 代理同样拒绝合成默认值 | 缺 `burialCn10/pocketDistAng/conservation` 返回 **400**；空 atoms/resNames、缺 pocketCenter/radius 返回 **400**；非法/野生型不匹配/越界突变失败。`internal/apiserver/server_test.go`、`internal/decision/web_vectors_test.go` |
| **S12** | snapshot 把 timestamp 纳入哈希，同输入两次哈希不同 | 只哈希 canonical inputs；timestamp 与 measurements 独立；新增 verify 端点与测试 | 同输入两次 sha 相同；原件 `valid=true`；篡改 structure/PML/metric 后 `valid=false`。`evidence/provenance.log` |
| **S13** | 12 个工具标 `liveExecutable:true`，实际只做几何代理 | 全部改为 `liveExecutable:false`、`executionMode:"proxy"`；UI 显示 proxy；删除未执行的 −8.09 亲和力和 RDKit 描述符；外部包未调用写入 Source/Status | `TestInvokeAllStructuralBiologyTools` 逐项断言 proxy；`/api/v1/tooluniverse/tools` 与 UI 一致。`internal/tooluniverse/registry_test.go` |
| **S14** | 文档称 CI 发布 Pages，实际只有 test/build | workflow 增加 verify、evidence/artifact 上传、configure/upload/deploy-pages；仅 main push 部署 | `.github/workflows/ci-and-pages.yml`；Pages URL 写入 README。实际远端部署需仓库 main 推送后由 GitHub Actions 执行，本地不能伪称已部署 |
| **S15** | `go.mod` 声明 1.27.3，CI 写 1.23，靠工具链隐式下载 | CI 改 `1.27.x`；本地验证使用 go1.27.3；构建标签与版本文件统一 | `go version go1.27.3`；`evidence/verify_summary.txt`、`.github/workflows/ci-and-pages.yml` |

## 额外修复（原表未单列）

- **数据来历**：提交 T6P 参考坐标与 estimated conservation 表；生成器头部含输入 sha256；`docs/DATA_PROVENANCE.md` 明确“无 MSA / 非 docking pose”。
- **生物审计对抗性**：新增 7 个对照（正常、全局镜像、随机噪声、缺残基区间、拉伸肽键、移除 CB、局部 D-氨基酸）。镜像 **338 个手性异常 / score 38.2**，噪声 **360 breaks + 360 peptide outliers / score 15.8**，局部 D-型 **6 个异常**。ZmRA3 原数值不变。`evidence/bio_audit.log`。
- **清理**：删除 `apps/web-desktop`、`apps/web-mobile`、`proto/molecule.proto`、`plddt.gs`；新增 LICENSE/CHANGELOG/VERSION；源码工作树 **13,798,077 bytes**（不含 `.git`、`dist`、`evidence`）。
- **体积**：六平台二进制仅写入 `dist/`，不跟踪；源码 zip 由 `make release` 生成并检查 ≤30 MB。

## 仍需外部复核的不利事项

1. Holdout 没有直接 ZmRA3 定点实验标签；文献转移和 motif 推断可能高估或低估具体替换。
2. 保守度不可复现为 MSA；T6P 不是可信对接 pose，因此决策模型的两个关键结构输入仍有不确定性。
3. 四分类每类只有 7–8 条，4×4 矩阵和每类 F1 的置信区间很宽；不能据此宣称四分类达到论文级泛化。
4. 未运行 FoldX、PROVEAN、SIFT 或 ESM-1v；已运行 ESM-2 8M 零样本基线，但它不能替代 ESM-1v/FoldX，且与 severity 的相关不显著。
5. 快照没有签名、可信时间戳或链上锚定，只能做输入完整性复验。
6. 真实 GPU/不同浏览器的人工兼容性仍有限；本次使用 Chromium SwiftShader 验证 WebGL，而非所有桌面 WebView。
