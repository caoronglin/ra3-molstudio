# MolStudio 品牌资产

本目录是 MolStudio 视觉标识的唯一真源。`originals/` 存未经缩放的原图，根目录存实际发布用尺寸。

## 文件

| 文件 | 尺寸/体积 | 用途 |
|---|---|---|
| `favicon.ico` | 6.6 KB（含 16/32/48） | 浏览器标签页图标；内联到工作台与文档页 |
| `apple-touch-icon.png` | 180×180，37 KB | iOS 添加到主屏；内联到工作台与文档页 |
| `molstudio-icon-64.png` | 64×64，6.1 KB | 小尺寸图标位 / PWA manifest |
| `molstudio-icon-192.png` | 192×192，42 KB | PWA / Android 主屏 |
| `molstudio-icon-512.png` | 512×512，268 KB | PWA 启动图 / 商店图标 |
| `molstudio-og-banner.jpg` | 1200×675，118 KB | Open Graph / 分享卡片（1.78:1） |
| `molstudio-splash-art.jpg` | 1200×675，112 KB | 启动页 / 封面配图，README 展示 |
| `tooluniverse-ai-icon-128.png` | 128×128，22 KB | ToolUniverse 集成标识（文档、致谢页、README） |
| `tooluniverse-ai-icon-512.png` | 512×512，256 KB | 同上，高分辨率场合 |

`originals/` 下四张原图（2048×2048 应用图标、2720×1530 横幅与启动图、ToolUniverse 图标）用于重新导出任意尺寸，不要直接上线。

## 使用位置

- **GitHub Pages（`docs/` 目录）**：CI 工作流上传 `docs/` 作为 Pages 产物（Pages 源为 GitHub Actions）。
  - `docs/assets/brand/` 存放上刊副本（上表除 `originals/` 外的 9 个文件）。
  - `docs/site.webmanifest` 为 PWA 清单，引用 `assets/brand/molstudio-icon-64/192/512.png`。
  - `docs/index.html` 与 `docs/docs.html` 的 `<head>` 引用 favicon、Apple Touch Icon、manifest 与分享卡片 meta。
- **工作台单源构建（`web/template.html` → `web/build.go`）**：
  - `<!--BRAND_FAVICON-->`、`<!--BRAND_APPLE_TOUCH-->` 由 `web/build.go` 读取本目录并内联为 data URI；因此 `docs/index.html`、`web/index.html`、服务端与桌面端嵌入的 `web/index.html` 四份产物完全一致且自包含。
  - `<head>` 同时包含 `theme-color`、`og:*` 与 `twitter:card`；`og:image` 使用协议相对地址 `//caoronglin.github.io/ra3-molstudio/assets/brand/molstudio-og-banner.jpg`（构建门禁禁止发布 HTML 出现字面 `https://`）。
- **文档页（`services/mol-core-go/internal/apiserver/data/docs.html`）**：同样通过 `<!--BRAND_FAVICON-->` / `<!--BRAND_APPLE_TOUCH-->` 占位符由 `web/build.go` 内联，并生成 `docs/docs.html`。
- **README**：使用 `molstudio-og-banner.jpg` 作页首横幅、`molstudio-splash-art.jpg` 与 `tooluniverse-ai-icon-128.png` 作品牌展示，并引用 `assets/screenshots/` 的移动端截图。
- **桌面端（`cmd/desktop`）**：WebView 页面使用内联 favicon；原生窗口图标需在 `mygo` 后续版本支持后接入。

## 同步检查表

改动本目录后：

```bash
# 1) 同步 docs 发布副本（9 个上刊文件）
install -t docs/assets/brand -m 0644 \
  assets/brand/{favicon.ico,apple-touch-icon.png,molstudio-icon-64.png,molstudio-icon-192.png,molstudio-icon-512.png,molstudio-og-banner.jpg,molstudio-splash-art.jpg,tooluniverse-ai-icon-128.png,tooluniverse-ai-icon-512.png}

# 2) 重新生成四份自包含 HTML、docs/docs.html 与 web/build_manifest.json
go run web/build.go

# 3) 复验全部门禁
make verify
```

## 重新导出约定

```bash
# 应用图标：2048 原图 → 512 / 192 / 64 / 180 / ico
convert originals/molstudio-app-icon-2048.jpg -resize 512x512 molstudio-icon-512.png
convert originals/molstudio-app-icon-2048.jpg -resize 180x180 apple-touch-icon.png
convert originals/molstudio-app-icon-2048.jpg -define icon:auto-resize=48,32,16 favicon.ico

# 横幅：2720×1530 原图 → 1200×675（保持 16:9）
convert originals/molstudio-og-banner-2720x1530.jpg -resize 1200x675 -quality 82 molstudio-og-banner.jpg
```

压缩后单文件不超过 300 KB，保证首屏不被图标拖慢。
