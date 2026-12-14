# Changelog

本文件记录 v9 → v13 的能力、修复与**公开数字更正**。除本文件外，源码和当前文档不再使用旧版本号作为版本标识；历史数据集已改名为 `dev22` / `dev30`。

## v13.0.0 — 可信、可复现、可验证

### 撤回或更正的公开数字

1. **撤回固定叠合结果 `2.18 Å / TM 0.842 / GDT 0.815`。** 这些值曾与输入无关。真实 ZmRA3 ↔ 5DXL 结果为 **235 对、RMSD 4.57 Å、TM(target) 0.6585、TM(mobile) 0.5163、GDT-TS 0.540**；US-align 20261019 fixture 为 **246 对、4.64 Å、0.66330、0.52175**。
2. **撤回固定成药性 `78.3` 与口袋体积 `376.7 Å³`。** 面板不再预填；只有显式提供 Cα、残基名、经确认的口袋中心和半径才计算。Q1W5S8 离线快照中的成药性分数为 **67.1**、估计体积 **386.4 Å³**；该体积是 Cα 邻域经验估计，不是真实口袋容积。
3. **更正基准表述。** 旧 README/测试说明的 **95.5% Accuracy / 0.935 Macro-F1** 与代码实测不一致；当前 dev22、dev30 的代码实测均为 **100.0% / 1.000**，但全部标注 **train-fit，不用于结论**。新 holdout n=30 的四分类 Accuracy 为 **73.33%**（Wilson 95% CI **55.55%–85.82%**）、Macro-F1 **0.7417**；二分类 Accuracy **83.33%**（**66.44%–92.66%**）、Macro-F1 **0.8238**。多数类/BLOSUM62/Grantham 基线为 **63.33% / 63.33% / 56.67%**。
4. **撤回把历史保守度称为 ClustalO 实测的说法。** 仓库没有 MSA；该列改为 `estimated-legacy` 并附输入 sha256。
5. **撤回把 T6P 参考坐标称为“docked T6P”的暗示。** 它只是从旧前端恢复的参考点集，不是对接 pose；不再报告旧的 **−8.09 kcal/mol** 作为 DiffDock/Vina 结果。
6. **生物审计数值保持原口径**：ZmRA3 Rama favored **96.1%**、肽键均值 **1.335 Å**、HAD 距离 **6.52 / 9.35 / 7.54 Å**、authenticityScore **100.0**。这些是几何规则分数，不是结构真实性的概率。

### 结构叠合

- 新增 Needleman–Wunsch / BLOSUM62（open −11、extend −1）对应关系；无序列时使用有序偏移和距离指纹。
- 新增最多 5 轮 4.5 Å 互为近邻精修与最多 8 轮 TM-align 风格距离 DP。
- 新增 `tmNormMax`、`tmNormMin`、`tmByTarget`、`tmByMobile`、`coverageMobile/Target`、PDB 残基映射和旋转/平移。
- 恒等、N 端偏移 10、随机顺序三条不变性进入测试；5DXL fixture 入库，缺失时 `t.Fatal`。

### 数字溯源与前端

- 所有主要数值面板初始为 `—` 并带 `data-source`；「来源」浮层显示函数、输入 sha256、版本、UTC 时间/快照封存时间和离线标记。
- 删除 `cons=0.72`、`plddt=85`、非 Zm 蛋白质心当口袋中心等回退；缺失描述子时显式失败。
- 决策公式不再由 JavaScript 重写：Go 生成全部 7220 个突变的 gzip 快照和 109 条向量（100 有效 + 9 非法），Go 测试校验哈希与逐字段输出。
- 建立 `web/template.html` + `web/vendor/` + Go 构建脚本；`web/index.html`、server、desktop、`docs/index.html` 同源生成且 md5 相同。
- Three.js、Lucide、Tailwind 全部内联；构建产物零 CDN、零字面 `https://`，可 `file://` 打开。
- 无 WebGL 时显示明确提示，不让整个脚本初始化中断。

### 存证

- 快照哈希改为 `sha256(canonical_json(inputs))`，时间戳不参与哈希。
- `computedAt`/`timestamp` 与 `measurements` 作为独立回执字段。
- 新增 `POST /api/v1/provenance/verify`；同输入同 sha，篡改返回 `valid:false`。仍无签名/可信时间戳/链上锚定。

### 认证、安全与 CI

- OIDC ID Token 通过 JWKS 验签，支持 RS256/ES256，校验 `alg` 白名单、`kid`、`iss`、`aud`、`exp`、`nonce`；`alg:none`、错签名、错 issuer、未知 kid 均 401。
- sandbox 默认关闭，`-enable-sandbox` 显式开启；非 loopback 拒绝启动；dev-login 不再在响应体返回 token。
- 1 MiB 请求体上限与 413、HTTP 四个超时、SIGTERM 优雅退出、`/mcp` 20 rps / burst 40 令牌桶与 429。
- CORS 改为显式 allowlist；`/mcp`、项目接口和 snapshot 写接口默认要求会话，只读计算匿名白名单写入用户指南。
- CI 使用 `1.27.x`，执行 `make verify`，上传 evidence/二进制，并增加 `actions/deploy-pages` 部署。

### 数据与工程

- 新增 `scripts/gen_zmra3_profile/`：PDB + T6P 参考 + estimated conservation → `zmra3_data.go`，头部含输入 sha256；重跑幂等。
- 新增 `datasets/zmra3_holdout_v1.json` 与标签协议；dev 数据明确降级。
- `apiserver` 覆盖率 75.1%，`decision` 93.4%，`geom` 95.2%，全仓 82.8%。
- 删除无构建/测试的 `apps/web-desktop`、`apps/web-mobile`、`proto/molecule.proto` 与 `plddt.gs`；不再保留仓库内大型 `dist_*`/`bin` 二进制。
- 新增 MIT `LICENSE`、`VERSION`、`ACCEPTANCE.md`、`EVIDENCE.md`、`docs/METHODS.md`、`docs/DATA_PROVENANCE.md`。

## v12.0.0 — ChimeraX 交互与 ToolUniverse 接入

- 增加 ChimeraX 风格光照、轮廓、氢键开关、命令日志与 `.cxc` 导出。
- 接入 12 个 ToolUniverse 结构生物学工具条目和 MCP 列表。
- **遗留问题在 v13 更正**：这些条目的 `liveExecutable:true` 与实际不符；v13 全部改为 `liveExecutable:false` / `executionMode:"proxy"`，并移除未执行的外部亲和力与 RDKit 描述符数字。

## v11.0.0 — 三子模型、MJ 交叉检查与批量筛选

- 增加堆积/理化/进化子模型、共识度、Miyazawa–Jernigan 接触代理、批量突变与 CSV。
- 扩展到 30 条开发基准；当时报告的高准确率属于同轮调参的 in-sample 结果。
- 增加浏览器端按下标截取片段的 Kabsch 叠合；该实现会在 N 端偏移或输入乱序时产生错误对应关系，v13 已重写。

## v10.0.0 — DMS、接触图与在线结构拉取

- 增加 20-AA DMS 热图、10 Å Cα 接触图、序列理化指标、AFDB/RCSB 拉取和 `.pml` 导出。
- 部分面板使用预填演示数字，后续在 v13 被认定为不可溯源并清除。

## v9.0.0 — 初始突变决策与生物审计

- 建立 Grantham/BLOSUM/掩埋度/口袋距离启发式决策模型和 HAD motif/Ramachandran/肽键审计。
- 建立 22 条开发基准。早期文档的 95.5% / 0.935 与测试实际输出不一致，v13 予以撤回并改为 train-fit 明示。
- 项目数据文件名中的旧版本号在 v13 改为 `ra3_projects.json`。

## v6.1 — 早期 PWA manifest 标识

- 旧 `/manifest.json` 中的版本字符串与实际代码不一致；v13 起由 `VERSION` 经 `//go:embed` 统一生成。
