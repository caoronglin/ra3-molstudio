# MolStudio 品牌资产

本目录是 MolStudio 视觉标识的唯一真源。`originals/` 存未经缩放的原图，根目录存实际发布用尺寸。

## 文件

| 文件 | 尺寸/体积 | 用途 |
|---|---|---|
| `favicon.ico` | 6.6 KB（含 16/32/48） | 浏览器标签页图标 |
| `apple-touch-icon.png` | 180×180，37 KB | iOS 添加到主屏 |
| `molstudio-icon-64.png` | 64×64，6.1 KB | 小尺寸图标位 |
| `molstudio-icon-192.png` | 192×192，42 KB | PWA / Android 主屏 |
| `molstudio-icon-512.png` | 512×512，268 KB | PWA 启动图 / 商店图标 |
| `molstudio-og-banner.jpg` | 1200×675，118 KB | Open Graph / 分享卡片（1.78:1） |
| `molstudio-splash-art.jpg` | 1200×675，112 KB | 启动页 / 封面配图 |
| `tooluniverse-ai-icon-128.png` | 128×128，22 KB | ToolUniverse 集成标识（文档、致谢页） |
| `tooluniverse-ai-icon-512.png` | 512×512，256 KB | 同上，高分辨率场合 |

`originals/` 下四张原图（2048×2048 应用图标、2720×1530 横幅与启动图、ToolUniverse 图标）用于重新导出任意尺寸，不要直接上线。

## 使用位置

- **GitHub Pages（`gh-pages` 分支）**：仓库根放置 `favicon.ico`、`apple-touch-icon.png`、`icon-192.png`、`icon-512.png`、`og-banner.jpg`、`site.webmanifest`，由 `index.html` / `studio.html` / `docs.html` 的 `<head>` 引用。改动图标后两处都要同步。
- **本地桌面端（`cmd/desktop`）**：WebView 窗口图标。
- **分享卡片**：`og:image` 使用绝对地址 `https://caoronglin.github.io/ra3-molstudio/og-banner.jpg`，换域名时需同步修改三个页面的 meta。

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
