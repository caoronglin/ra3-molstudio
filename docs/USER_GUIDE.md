# RA3·MolStudio v9.0 使用文档

RA3·MolStudio 是基于纯 Go 零 CGO（MyGo 原生桌面 + 无头 Web 服务）与 Ant Design / AntV / Ant Motion / Ant Design X 设计体系构建的结构生物学科研工作台。

## 1. 快速启动

### 方式 A：本地桌面版（免登录、开箱即用）
下载对应平台二进制直接运行（默认内置单机科研模式，无需配置任何账号）：
```bash
# 打开 MyGo 原生科研控制台
./ra3-molstudio-desktop-v9-linux-amd64

# 一键直达 3D 分子工作台（跳过控制台）
./ra3-molstudio-desktop-v9-linux-amd64 -direct

# 指定本地项目数据目录
./ra3-molstudio-desktop-v9-linux-amd64 -data-dir ~/.ra3-molstudio
```

### 方式 B：Web 服务端（标准 OIDC 1.0 单点登录）
```bash
# 接入任意标准 OIDC IdP（Keycloak / Authing / Auth0 / Okta / 校园统一认证）
./ra3-molstudio-server-v9-linux-amd64 \
  -addr :8080 \
  -oidc-issuer https://idp.example.edu.cn/realms/bio \
  -oidc-client-id ra3-molstudio \
  -oidc-client-secret "$OIDC_SECRET" \
  -oidc-redirect-uri https://molstudio.example.edu.cn/api/v1/auth/oidc/callback

# 无外部 IdP 时直接启动内置 OIDC Sandbox 体验模式
./ra3-molstudio-server-v9-linux-amd64 -addr :8080
```

## 2. OIDC 认证接口说明（已完全移除多租户）
- `GET /api/v1/auth/config`：返回当前 OIDC 状态（`oidcEnabled`、`issuer`、`sandboxMode`）。
- `GET /api/v1/auth/oidc/login`：自动通过 `/.well-known/openid-configuration` 发现授权端点，生成 `state`、`nonce` 与 **PKCE S256** `code_challenge` 并重定向至 IdP。
- `GET /api/v1/auth/oidc/callback`：校验 `state` 与 `code_verifier`，换取 `id_token` 并签发 `HttpOnly SameSite=Lax` 会话 Cookie。
- `POST /api/v1/auth/oidc/dev-login`：在未配置外部 `issuer` 时提供本地 OIDC Sandbox 签发入口。
- `GET /api/v1/auth/me` & `POST /api/v1/auth/logout`：查询当前 OIDC 用户身份与登出。

## 3. 核心科研模块与快捷键
- **`⌘K / Ctrl+K` 全局快捷入口**：一键跳转任意残基、突变评估、20-AA DMS 热图、生物学真实性审计、5DXL 叠合、AI 助手或 PyMOL 导出。
- **Ant Design X 科研 AI 助手**：右侧一键唤起，采用 `Prompts → ThoughtChain → Bubble → X-Card` 交互范式，直接调用后端 `/mcp` 工具链。
- **立体化学与生物学真实性审计**（`POST /api/v1/qc/bio-audit`）：实测计算 Ramachandran $(\phi, \psi)$ 分布、肽键键长、Cα 连续性与 HAD 超家族催化基序三维距离。
- **20-AA 深度饱和突变扫描**（`POST /api/v1/decision/dms-matrix`）：基于真实 Q1W5S8 序列、Grantham 距离、BLOSUM62 与 `AF-Q1W5S8` 埋藏度输出 Pareto 前沿靶点。

## 4. AI Agent MCP 协议接入 (`/mcp`)
支持 Streamable HTTP JSON-RPC 2.0，可直接接入外部 AI Agent，内置 5 个工具：
`evaluate_mutation`、`dms_matrix`、`bio_audit`、`msa_conservation`、`db_registry`。
```bash
curl -s -X POST http://127.0.0.1:8080/mcp \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"evaluate_mutation","arguments":{"mutation":"S68D"}}}'
```
