# MolStudio v13 用户指南

## 1. 启动模式

### 1.1 本地桌面（零登录）

```bash
cd services/mol-core-go
go run ./cmd/desktop
```

桌面端在 `127.0.0.1` 的随机端口启动内嵌服务，`auth.Enabled=false`，所有请求解析为 `auth.LocalUser()`。无图形显示环境时原生窗口无法打开，但 HTTP 服务与测试仍可运行。

### 1.2 Headless 服务器

```bash
go run ./cmd/server -addr 127.0.0.1:8080
```

默认 `auth.Enabled=true`，但没有配置外部 issuer、也没有开启 sandbox，因此受保护接口暂时没有登录途径；健康检查、UI 和匿名只读计算仍可用。生产环境应配置外部 OIDC：

```bash
go run ./cmd/server \
  -addr 0.0.0.0:8080 \
  -oidc-issuer https://idp.example.org \
  -oidc-client-id ra3-molstudio \
  -oidc-client-secret "$OIDC_CLIENT_SECRET" \
  -oidc-redirect-uri https://molstudio.example.org/api/v1/auth/oidc/callback \
  -session-secret "$SESSION_SECRET" \
  -secure-cookie
```

也可用 `OIDC_ISSUER`、`OIDC_CLIENT_ID`、`OIDC_CLIENT_SECRET`、`OIDC_REDIRECT_URI`、`OIDC_JWKS_URI`、`SESSION_SECRET`、`SECURE_COOKIE`、`CORS_ALLOWED_ORIGINS` 环境变量。

### 1.3 Sandbox（默认关闭）

```bash
go run ./cmd/server -addr 127.0.0.1:8080 -enable-sandbox
```

- 必须显式 `-enable-sandbox`；
- 仅当 `-addr` 为 `127.0.0.1`、`localhost` 或 `[::1]` 时允许；`:8080`、`0.0.0.0:8080` 和非 loopback 地址会直接报错退出；
- `POST /api/v1/auth/oidc/dev-login` 只在 sandbox 模式可用，其他情况返回 403；
- 响应体只含用户与 `authenticated:true`，**不返回 token**；会话仅通过 HttpOnly Cookie 下发。

## 2. 鉴权策略与匿名白名单

当 OIDC 启用时，会话来自：

```text
Cookie: ra3_oidc_session=<HS256 JWT>
Authorization: Bearer <session JWT>
```

Bearer 接受的是 **MolStudio 会话 JWT**，不是外部 IdP 的 ID Token。

### 2.1 默认要求会话

| 路径 | 策略 |
|---|---|
| `/mcp`（GET/POST，OPTIONS 预检除外） | 必须有有效会话；否则 401，JSON-RPC 错误码 `-32001` |
| `/api/v1/projects`、`/api/v1/projects/switch`、`/api/v1/projects/*` | 全部要求会话；私有项目还校验 owner |
| `POST /api/v1/provenance/snapshot` | 要求会话（写操作） |

### 2.2 匿名只读/计算白名单

以下接口不修改项目或存证，允许匿名：

- 页面与元数据：`/`、`/index.html`、`/docs`、`/manifest.json`、`/sw.js`、`/api/v1/health`、`/api/v1/auth/config`、`/api/v1/auth/me`、`/api/v1/auth/logout`
- 内置结构：`GET /api/v1/structures/zmra3.pdb`
- 数据库/工具信息：`GET /api/v1/db/registry`、`GET /api/v1/db/query`、`GET /api/v1/tooluniverse/tools`、`GET /api/v1/docking/vina-status`
- 结构获取代理：`GET /api/v1/fetch/{afdb|pdb}/{id}`（仍受请求超时和上游错误映射限制）
- 结构解析与导出：`POST /api/v1/parse`、`/api/v1/pymol/compile`、`/api/v1/pymol/export`、`/api/v1/chimerax/export`
- 几何计算：`/api/v1/geom/rmsd`、`/api/v1/geom/superpose`、`/api/v1/geom/interface`、`/api/v1/geom/md-stats`
- 决策计算：`/api/v1/decision/evaluate`、`/evaluate-any`、`/rank`、`/scan`、`/dms-matrix`
- 质控计算：`/api/v1/qc/sequence-props`、`/contact-map`、`/druggability`、`/bio-audit`
- 比对熵：`POST /api/v1/msa/conservation`
- ToolUniverse 本地代理：`POST /api/v1/tooluniverse/invoke`
- 存证复核：`POST /api/v1/provenance/verify`（只重算，不写入）

`/api/v1/auth/oidc/login`、`/callback`、`/dev-login` 按 OIDC 流程单独处理。若部署者在反向代理层还有额外鉴权，应以代理配置为准。

## 3. HTTP 安全与资源限制

- 请求体上限 **1 MiB**；超过返回 **413**。同时检查 `Content-Length` 与实际读取，chunked 也生效。
- HTTP Server：`ReadHeaderTimeout=10s`、`ReadTimeout=30s`、`WriteTimeout=60s`、`IdleTimeout=120s`。
- `SIGTERM`/`SIGINT` 触发优雅退出，最长等待 4 秒；超时后强制关闭并以失败退出。
- `/mcp` 使用进程内令牌桶：默认 **20 requests/s，burst 40**；超额返回 **429** 与 `Retry-After: 1`。
- CORS 不再使用 `*`：默认允许 GitHub Pages、loopback HTTP 与 `file://` 的 `Origin: null`；其他来源的预检返回 403。可用 `-cors-origins https://host1,https://host2` 覆盖。`-disable-file-origin` 可拒绝 `file://`。
- 安全响应头：`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`、`X-Frame-Options: SAMEORIGIN`。
- Cookie 默认 `SameSite=Lax`、HttpOnly；`-secure-cookie`、`r.TLS` 或 `X-Forwarded-Proto: https` 时加 `Secure`。

## 4. OIDC ID Token 校验

外部 IdP 必须提供 discovery 文档与 `jwks_uri`（或用 `-oidc-jwks-uri` 显式指定）。服务端校验：

1. JWT 恰好三段，`alg` 仅允许 `RS256` / `ES256`；
2. 必须有 `kid`，并在 JWKS 中匹配 RSA 或 P-256 EC 公钥；未知 `kid` 拒绝，轮换时强制刷新一次；
3. `iss` 与 discovery/配置一致；
4. `aud` 包含 `client_id`；
5. `exp` 必填且未过期（30 秒时钟偏差），`iat` 不允许超前超过 5 分钟；
6. Authorization Code + PKCE 的 `state` 一次性，`nonce` 必须匹配；
7. `sub` 非空。

`alg:none`、错签名、错 `iss`、错 `aud`、未知 `kid` 均返回 401。伪造记录见 `evidence/http_forged_id_tokens.txt`。

## 5. 离线工作台与来源浮层

直接打开 `docs/index.html`，或由服务器访问 `/`。

- **3D 可用条件**：浏览器支持 WebGL。无 WebGL 时显示明确提示，不影响序列和分析面板。
- **初始状态**：后端健康检查失败时显示离线横幅；未载入快照的分析面板为 `—`/“不可用”。不会用常数冒充实时计算。
- **显式快照**：点击「载入随包离线快照」后，才显示 Q1W5S8 的生物审计、序列理化与成药性结果，并在来源中标记“离线快照”。
- **突变查询**：Q1W5S8 的全部 20×361 组合来自 Go 生成、gzip 压缩的决策表；每次查询显示输入 sha256。非 Q1W5S8 结构缺少描述子时拒绝评估。
- **来源浮层**：点击任意数值旁的「来源」，可查看计算函数、输入 sha256、版本、UTC 时间/快照封存时间、是否离线及限制备注。
- **联网增强**：PDB/AlphaFold 拉取只在用户主动操作时发生；失败不会清空已内置结构，也不会生成伪造数值。

## 6. 结构叠合

在「结构」面板：

- 「运行」对当前结构做恒等自叠合；
- 「叠合 5DXL」使用内置 5DXL 参考坐标与序列，先做序列对应，再迭代精修；
- 结果显示 `alignedPairs`、`coverage`、RMSD、TM(target/mobile)、方法名与输入哈希；
- 离线时只有当前结构为 Q1W5S8 才使用预计算的恒等/5DXL 快照；其他结构必须连接后端。

API：

```bash
curl -sS http://127.0.0.1:8080/api/v1/geom/superpose \
  -H 'Content-Type: application/json' \
  -d '{"mobile":[[...]],"target":[[...]],"mobileSeq":"...","targetSeq":"..."}'
```

序列字段也接受 `mobileSequence` / `targetSequence`。不传序列时使用偏移/距离指纹，不再按数组下标强行配对。

## 7. MCP

`POST /mcp` 使用 JSON-RPC 2.0；启用 OIDC 时需会话。基础工具的入参/出参保持兼容：

- `evaluate_mutation`
- `dms_matrix`
- `bio_audit`
- `msa_conservation`
- `db_registry`

另有 `export_chimerax_cxc`、`tooluniverse_list` 与 12 个 ToolUniverse 代理项。`initialize` 返回协议版本、服务名与版本；`tools/list` 返回工具列表；`tools/call` 结果位于 `result.content[0].text`。未知工具返回 `-32601`，非法 JSON 返回 HTTP 400 / `-32700`。

`evaluate_mutation` 对 Q1W5S8 位置使用生成画像；位置超出 1–361 时必须显式提供 `burialCn10`、`pocketDistAng`、`conservation`，可选 `inIdr`、`inNls`、`plddt`，否则返回 `-32602`，不使用合成默认值。

## 8. ToolUniverse 表述

`/api/v1/tooluniverse/tools` 中 12 项均为：

```json
"liveExecutable": false,
"executionMode": "proxy"
```

它们只调用 MolStudio 内部的 Cα 几何、序列或决策代理，**不调用** FreeSASA、BioPandas、PyRosetta、DiffDock、MDAnalysis、MDTraj、OpenMM、Descriptastorus、ASE、HTMD、NGLView 或 PySCF 的 Python 包。返回的 `pythonSnippet` 是供外部环境使用的模板，不代表本次已经执行。尤其：

- 不报告 DiffDock/Vina 亲和力；
- 不把 Cα 邻居数称为真实 SASA；
- 不把 MJ 代理称为 Rosetta ΔΔG；
- 不报告未经 RDKit 计算的 T6P 描述符。

## 9. 存证

```bash
curl -sS -X POST http://127.0.0.1:8080/api/v1/provenance/snapshot \
  -H 'Content-Type: application/json' \
  -d '{"structureId":"AF-Q1W5S8","pmlScript":"show cartoon","metrics":{"rmsd":"0.00"}}'
```

响应中的 `sha256` 只覆盖规范化输入；`computedAt`/`timestamp` 与 `measurements` 独立。复验：

```bash
curl -sS -X POST http://127.0.0.1:8080/api/v1/provenance/verify \
  -H 'Content-Type: application/json' \
  -d '{"structureId":"AF-Q1W5S8","pmlScript":"show cartoon","metrics":{"rmsd":"0.00"},"sha256":"0x..."}'
```

当前没有数字签名、可信时间戳或链上锚定；“存证”仅指可复验的输入哈希回执。
