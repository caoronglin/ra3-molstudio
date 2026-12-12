# MolStudio v10 · PyMOL-Grade Pure-Go Structural Biology Platform & ZmRA3 Showcase

> Zero-CGO Go 1.27.3 structural biology workbench (MyGo v0.11.1 local desktop GUI + OIDC 1.0 headless web server) with an interactive static 3D showcase for maize (*Zea mays*) **RAMOSA3 (ZmRA3, UniProt `Q1W5S8`)**.

## Highlights

- **PyMOL-Grade Minimalist UI (`RA3_MolStudio_v10_Pro.html`)**: 46px single top bar, 40px left floating PyMOL icon rail, interactive `PyMOL>` command line, real-time 3D WebGL viewport, 4 structured icon panels (`结构`, `突变`, `质控`, `数据`), and an Ant Design X (`RICH`) AI Copilot connected to `/mcp`.
- **Dual Zero-CGO Deployment (`CGO_ENABLED=0`)**:
  - **Local Desktop GUI (`cmd/desktop`)**: Built with `github.com/egoist/mygo` v0.11.1 — zero login, zero multi-tenant complexity, instant local project snapshots + native WebView.
  - **Headless Web Server (`cmd/server`)**: Standard **OpenID Connect 1.0** (`.well-known/openid-configuration` discovery + PKCE S256 + ID Token validation + HttpOnly sessions + OIDC Sandbox mode) and single-level user projects.
- **Biologically Verified Computation & Benchmark**:
  - **v9.0 Mutation Decision Engine** (`internal/decision`): Grantham (1974) + BLOSUM62 + smooth logistic cavity attenuation; validated on 22 ZmRA3 mutations (`datasets/zmra3_mutation_benchmark_v9.json`) with **95.5% Accuracy**, **0.935 Macro-F1**, and **Spearman $\rho = 0.884$**.
  - **Real Stereochemistry & HAD Audit** (`internal/qc/bio_audit.go`): `AF-Q1W5S8.pdb` Ramachandran Favored **96.1%** (Outliers 0.3%, `n=359`), peptide bond `1.335 Å`, HAD Motif I/III/IV (`D108–D110 6.52 Å`, `D108–K278 9.35 Å`, `D108–D304 7.54 Å`, `D108–D308 7.50 Å`, `D304–D308 6.86 Å`) — all `PASS`.
- **GitHub Pages (`gh-pages` branch)**:
  - `index.html`: Dedicated static interactive 3D showcase for **ZmRA3 (`Q1W5S8`)** with real `AF-Q1W5S8.pdb` coordinates, docked `T6P`, Ramachandran canvas, HAD audit, and 22-mutation interactive explorer.
  - `studio.html`: Full **MolStudio v10** general-purpose PyMOL-grade workbench.
  - `docs.html`: Platform user guide, OIDC 1.0 deployment guide, and `/mcp` reference.

## Quick Start

```bash
# Run all 11 Go packages (unit tests + v9.0 22-mutation benchmark + OIDC E2E + MyGo UI render)
cd services/mol-core-go
go test -count=1 ./...

# Launch local zero-login MyGo desktop GUI
go run ./cmd/desktop

# Launch headless OIDC 1.0 web server (OIDC Sandbox enabled by default when no issuer env is set)
go run ./cmd/server -addr :8080
```

## Downloads (预编译二进制)

二进制**不进 git 树**（`.gitignore` 排除 `dist_v*/` 与 `bin/`），全部以附件形式挂在 GitHub Release 上：

| 版本 | 地址 | 内容 |
|---|---|---|
| 1.0.0 | <https://github.com/caoronglin/ra3-molstudio/releases/tag/v1.0.0> | 43 个可执行文件（v3 ~ v10 各代 × linux-amd64 / darwin-arm64 / windows-amd64）+ `SHA256SUMS.txt` |

```bash
# 命令行一次性拉齐（gh CLI）
gh release download v1.0.0 --repo caoronglin/ra3-molstudio

# 或用 curl 直取最新服务端
curl -LO https://github.com/caoronglin/ra3-molstudio/releases/download/v1.0.0/molstudio-server-v10-linux-amd64
chmod +x molstudio-server-v10-linux-amd64 && ./molstudio-server-v10-linux-amd64 -addr :8080
```

`dist_v10` 是当前一代，`dist_v3` ~ `dist_v9` 仅作回归对照。校验：

```bash
sha256sum -c SHA256SUMS.txt
```

## Live Site & Repository

| 入口 | 地址 |
|---|---|
| 仓库 | <https://github.com/caoronglin/ra3-molstudio> |
| 静态站点 | <https://caoronglin.github.io/ra3-molstudio/> |
| ZmRA3 展示页 | <https://caoronglin.github.io/ra3-molstudio/index.html> |
| 通用工作台 | <https://caoronglin.github.io/ra3-molstudio/studio.html> |
| 文档 | <https://caoronglin.github.io/ra3-molstudio/docs.html> |

### 分支职责

| 分支 | 内容 | 触发 |
|---|---|---|
| `main` | Go 源码（11 个包）、前端源码、数据集、`docs/`、`assets/brand/` | CI：`go test ./...` + 6 个零 CGO 交叉编译产物 |
| `gh-pages` | 三个自包含 HTML + 图标/OG 资源 + `.nojekyll` | GitHub Pages 直接发布（`build_type: legacy`，源 `gh-pages /`） |

CI 不参与发布：`main` 上只做测试与交叉编译，站点内容变更必须落到 `gh-pages`。

```bash
# 首次克隆后拉全两个分支
git clone https://github.com/caoronglin/ra3-molstudio.git && cd ra3-molstudio
git branch -a

# 发布站点更新
git checkout gh-pages
# 修改 index.html / studio.html / docs.html
git commit -am "deploy(gh-pages): <what changed>"
git push origin gh-pages
```

Pages 设置（如需重建）：**Settings → Pages → Deploy from a branch → `gh-pages` / `/ (root)`**。品牌图标与分享卡片随 `gh-pages` 根目录发布，源文件见 `assets/brand/`。

## Author

- **曹荣麟 (Ronglin Cao)** · 西北农林科技大学 生命科学学院 生技2402 (`2024014209`)
