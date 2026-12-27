# Yomitomo 版本发布指南

本文记录从上一版本 tag 到对外发布的文档与产物同步流程。MyGo 过渡升级、签名密钥与安装包切换细节同时见 [apps/desktop/UPGRADE_FROM_ELECTRON.md](../apps/desktop/UPGRADE_FROM_ELECTRON.md)。

## 范围与原则

- **版本区间**：以 `git tag vX.Y.Z` 为界，用 `git log vPREV..HEAD --oneline --no-merges` 核对变更，避免只写 milestone 中途草稿而漏掉后续迭代。
- **用户向 vs 工程向**：根目录 `CHANGELOG*.md` 与官网 changelog 面向用户；工程条目可写进 CHANGELOG 的 Engineering，不必全部塞进更新弹窗 JSON。
- **多语言**：根目录 changelog 维护中英文；官网文档、changelog 与 release-notes JSON 同步维护 `zh-CN`、`en`、`ja` 三种语言。
- **发布日**：各处的「发布日期 / Released」与计划打 tag 的日期一致（例如与 `HEAD` 提交日或约定发布日对齐）。

## 发布前检查（代码）

从仓库根目录：

```bash
mise run check
```

该命令覆盖与 CI 相同的完整门禁；无 mise 时使用根目录 `AGENTS.md` 中列出的等价命令。

第三方声明 `THIRD_PARTY_NOTICES.md` 会打进应用并在「关于 → 开源许可证」展示。生成与校验命令：

```bash
pnpm licenses:check
```

失败时运行 `pnpm licenses:generate` 并提交结果。清单覆盖：

- `@yomitomo/desktop` 依赖与被 Vite 打包进渲染层的 `devDependencies`（含工作区依赖）
- `apps/desktop/cmd/yomitomo` 在 macOS (`darwin/arm64`) 与 Windows (`windows/amd64`) 实际链接的 Go 模块
- `apps/desktop/native/yomitomo-embed` 的 Cargo 正常与构建依赖
- `apps/desktop/src/renderer/src/vendor/*/UPSTREAM.md` 声明的 vendored 组件与随包字体

新增仅用于构建或测试的桌面端 npm `devDependencies` 时，将其加入 `scripts/generate-third-party-notices.mjs` 的 `desktopToolPackages`。

确认 `apps/desktop/package.json` 的 `version` 与 `apps/desktop/internal/host/host.go` 中的 `AppVersion` 与目标版本一致。

### 应用包内容与本地向量库

- 打包由 `apps/desktop/mygo.config.ts` 驱动，`buildCommand` 会执行 `apps/desktop/scripts/prepare-resources.mjs`：
  1. 构建 React 渲染层（用于网页提取器、按需 WebView 兜底及资源清单元数据）并暂存到 `apps/desktop/resources/frontend-dist`。
  2. 暂存目标平台的 Rust 本地向量推理桥（`native/yomitomo-embed`）与 ONNX Runtime 动态库（`darwin-arm64` 或 `windows-amd64`）。
- 打包前需在目标平台先编译 Rust 向量桥：

```bash
cargo build --release --manifest-path apps/desktop/native/yomitomo-embed/Cargo.toml
```

- 正式构建缺少对应平台的向量桥或 ONNX Runtime 动态库时，`prepare-resources.mjs` 会直接报错退出（仅本地开发调试可显式传 `--allow-missing-native` 或 `YOMITOMO_ALLOW_MISSING_EMBED=1`）。
- 安装包必须在目标操作系统上构建并签名，不能从 macOS 交叉打包 Windows NSIS 安装包。

### 更新与从 Electron 过渡

- **MyGo 自更新**：发布源为 `https://download.yomitomo.app/updates`，构建期注入 `MYGO_UPDATER_PUBLIC_KEY` 与 `MYGO_UPDATER_PRIVATE_KEY`。每个平台发布 `update-<target>.json`、`yomitomo-<version>-<target>.tar.gz` 及可选 `.delta`。
- **Electron 过渡版本**：对仍在旧 Electron 版本的存量用户，需同时使用 `apps/desktop/packaging/scripts/generate-transition-manifests.mjs` 签发 macOS Sparkle 过渡包（`Yomitomo-<version>-mac-arm64.zip` + `appcast-mac-arm64.xml`，保留 `SUPublicEDKey`）与 Windows 过渡清单（`Yomitomo-<version>-win-x64.exe` + `latest.yml`，携带 `packaging/windows/electron-migration.nsh`）。详细命令见 [UPGRADE_FROM_ELECTRON.md](../apps/desktop/UPGRADE_FROM_ELECTRON.md)。
- 官网手动下载入口与 Download Worker 预期安装包名称为 `Yomitomo-<version>-mac-arm64.dmg` 和 `Yomitomo-<version>-win-x64.exe`，上传 Release 资产前需与该命名对齐。

## 发布前检查（预置模型）

预置供应商和模型列表在 `packages/shared/src/providers/providers.ts`，手工维护。发布前对照 models.dev：

```bash
pnpm providers:check
```

脚本只输出报告，不改文件。按供应商列出四类条目，逐条人工处理：

| 条目 | 处理 |
| --- | --- |
| `deprecated` | 从 `modelNames` 移除；若是默认的 `modelName`，换成仍在售的模型 |
| `not listed` | models.dev 未收录，不代表已下线。到供应商文档核实后再决定是否保留 |
| `new` | 上一个 tag 之后发布的文本模型。是否加入预置、是否设为默认，由产品判断 |
| `output limit` | `maxOutputTokens` 与 models.dev 不一致或缺失，核实后更新 |

`modelsDevId` 是供应商在 models.dev 的 ID，脚本和 Go 端花费估算（`apps/desktop/internal/store/model_pricing.go`）共用；新增预置时同步保持映射一致。LLM 请求适配与思考参数在 `apps/desktop/internal/llm/client.go` 维护。

## 发布前检查（Download Worker）

Download Worker 是官网下载入口和自动更新 feed 的分发层，入口域名为
`https://download.yomitomo.app`，优先回源 Cloudflare R2（`public-releases/yomitomo/`），
未命中（如超出保留窗口的历史版本）或上游异常时回退到 GitHub Release。每次发布前都应把它作为独立链路检查；如果本轮修改了
`apps/download/**`、`apps/download/cloudflare.config.ts`、根目录部署脚本或下载/更新 asset
命名规则，在公开发布前部署 Worker：

```bash
pnpm --filter @yomitomo/download test
pnpm --filter @yomitomo/download typecheck
pnpm deploy:download
```

如果本轮没有改动 Worker 代码或配置，可以跳过部署，但发布后 smoke check 仍必须执行。

阅读记忆模型直接从 ModelScope 或 Hugging Face 的固定版本下载，不需要单独发布到 R2。
清单与随附声明随客户端提供；来源和下载验证见
[阅读记忆模型下载](reading-memory-model-distribution.md)。

## 发布前：图片资源（按需）

每次发布前过一遍图片是否仍符合当前产品。不必每版都换图；本版改了阅读器、设置、主题或品牌呈现时，同步更新截图或插画。

### 应用更新弹窗封面

路径：`apps/desktop/src/renderer/src/assets/update/`

| 文件 | 用途 |
| --- | --- |
| `updater-cover-lighter.webp` | 亮色 / 浅色主题下「发现新版本」「更新说明」弹窗头图 |
| `updater-cover-darker.webp` | 暗色主题下的同一弹窗头图 |

Native UI（`apps/desktop/internal/native/updates.go`）与 React 回退界面（`apps/desktop/src/renderer/src/shell/app-update-dialog.tsx`）共用这两张头图。

### 官网与 README 示意图（可选）

与帮助文档、README 中 `<picture>` / `![...](apps/web/public/assets/...)` 一致的资源通常在 `apps/web/public/assets/`（如 `read.webp`、`webpage.webp`、`epub.webp`）及 `apps/web/public/assets/carousel/`（落地页轮播）。若 UI 与文档描述不一致，在发布前重截并保留多宽度 `*-1600.webp` / `*-2400.webp` 源图，避免文档仍展示旧界面。

## 文档与资源清单

按新版本 `X.Y.Z` 逐项更新（将 `0.7.0` / `v0-7-0` 替换为实际版本）。

| 用途 | 路径 | 说明 |
| --- | --- | --- |
| 仓库 changelog（英） | `CHANGELOG.md` | 新增 `## X.Y.Z - YYYY-MM-DD` 节；旧版本保留 |
| 仓库 changelog（中） | `CHANGELOG_zh.md` | 与英文结构对应 |
| 项目 README | `README.md`, `README_zh.md` | 核心能力等与当前产品一致即可，不必复述整份 changelog |
| 官网 changelog 索引 | `apps/web/src/content/docs/changelogs/index.md` | 摘要 + 发布日期 |
| 官网 changelog 索引（英） | `apps/web/src/content/docs/en/changelogs/index.md` | 同上 |
| 官网 changelog 索引（日） | `apps/web/src/content/docs/ja/changelogs/index.md` | 同上 |
| 官网 changelog 详情 | `apps/web/src/content/docs/changelogs/v0-X-Y-Z.md` | 可从根 CHANGELOG 精简 |
| 官网 changelog 详情（英） | `apps/web/src/content/docs/en/changelogs/v0-X-Y-Z.md` | 同上 |
| 官网 changelog 详情（日） | `apps/web/src/content/docs/ja/changelogs/v0-X-Y-Z.md` | 同上 |
| 官网字体 | `apps/web/src/fonts` | 运行 `pnpm --filter @yomitomo/web fonts` 并提交变化，新文案的字符才会进入字体子集 |
| 帮助文档（中） | `apps/web/src/content/docs/docs/*.md` | 按功能变更按需改 `index`、`reader`、`settings`、`library`、`stats-and-faq` 等 |
| 帮助文档（英） | `apps/web/src/content/docs/en/docs/*.md` | 与中文页面对齐 |
| 帮助文档（日） | `apps/web/src/content/docs/ja/docs/*.md` | 与中文页面对齐 |
| 更新弹窗（打包进应用） | `apps/desktop/resources/release-notes/zh-CN/X.Y.Z.json` | 短亮点，`audience`: `reader` / `settings` |
| 更新弹窗（打包进应用） | `apps/desktop/resources/release-notes/en/X.Y.Z.json` | 同上 |
| 更新弹窗（打包进应用） | `apps/desktop/resources/release-notes/ja/X.Y.Z.json` | 同上 |
| 更新弹窗（官网 CDN） | `apps/web/public/release-notes/zh-CN/X.Y.Z.json` | **与 desktop resources 内容保持一致** |
| 更新弹窗（官网 CDN） | `apps/web/public/release-notes/en/X.Y.Z.json` | 同上 |
| 更新弹窗（官网 CDN） | `apps/web/public/release-notes/ja/X.Y.Z.json` | 同上 |

### release-notes JSON 约定

- 顶层：`version`、`highlights[]`。
- 每条 highlight：`type`（`new` | `changed` | `fixed` | `deprecated`）、`title`、`description`、`audience`。
- 条数建议 4–6 条，面向「更新前 / 更新后」弹窗，不要粘贴完整 CHANGELOG。
- 每条从用户角度写清帮助谁、在什么场景、解决什么问题，不罗列功能名。
- 桌面端读取逻辑见 `apps/desktop/internal/host/release_notes.go`：
  - **更新前**：`remote` → `https://yomitomo.app/release-notes/{locale}/{version}.json`
  - **更新后**：`local` → `apps/desktop/resources/release-notes/...`
  - 开发环境 remote 失败时会回退 local，便于调试弹窗。

同步 public 与 resources（示例）：

```bash
cp apps/desktop/resources/release-notes/zh-CN/X.Y.Z.json apps/web/public/release-notes/zh-CN/X.Y.Z.json
cp apps/desktop/resources/release-notes/en/X.Y.Z.json apps/web/public/release-notes/en/X.Y.Z.json
cp apps/desktop/resources/release-notes/ja/X.Y.Z.json apps/web/public/release-notes/ja/X.Y.Z.json
```

## 发布后：R2 同步与 Download Worker smoke check

GitHub Release 公开为 latest 后，`.github/workflows/sync-release-to-r2.yml` 会自动将版本产物同步到
Cloudflare R2 的 `public-releases/yomitomo/`：
- 版本化产物（`.dmg`、`.zip`、`.exe`、`.tar.gz`、`.blockmap`、`.delta`）上传至 `yomitomo/releases/vX.Y.Z/`（长缓存）。
- 更新清单（`update-darwin-arm64.json`、`update-windows-amd64.json` 及过渡期 `appcast-mac-arm64.xml`、`latest-mac.yml`、`latest.yml`）在版本产物全部上传后再更新至 `yomitomo/latest/`（60 秒缓存）。
- R2 只保留最近 **5** 个正式版本，超出保留窗口的历史版本由 Download Worker 自动回退到 GitHub Release。
- 如需手动补齐或重跑同步，可手动触发 `Sync Release to R2` workflow（指定 `tag`，或留空回填最近 5 个正式版）。

`Sync Release to R2` 完成后、对外公告前，替换 `X.Y.Z` 并检查以下 URL：

```bash
curl -I https://download.yomitomo.app/releases/download/vX.Y.Z/Yomitomo-X.Y.Z-mac-arm64.dmg
curl -I https://download.yomitomo.app/releases/download/vX.Y.Z/Yomitomo-X.Y.Z-win-x64.exe
curl -fsSL https://download.yomitomo.app/updates/update-darwin-arm64.json
curl -fsSL https://download.yomitomo.app/updates/update-windows-amd64.json
curl -I https://download.yomitomo.app/updates/yomitomo-X.Y.Z-darwin-arm64.tar.gz
curl -I https://download.yomitomo.app/updates/yomitomo-X.Y.Z-windows-amd64.tar.gz
```

如果该版本仍承担 Electron 过渡升级，同时检查：

```bash
curl -fsSL https://download.yomitomo.app/updates/appcast-mac-arm64.xml
curl -I https://download.yomitomo.app/updates/releases/download/vX.Y.Z/Yomitomo-X.Y.Z-mac-arm64.zip
curl -fsSL https://download.yomitomo.app/updates/latest.yml
```

Worker 的 feed 和 manifest 优先读取 R2 的 `yomitomo/latest/`，未命中或异常时回退到 GitHub 的 latest 正式版，草稿阶段不会切换到新版本。
manifest/feed 的成功响应缓存为 60 秒，4xx 缓存为 10 秒。不要把缓存尚未刷新误判为发布失败。

## 发布顺序

1. PR 合并后，在合并提交上创建 annotated tag `vX.Y.Z`（`Release vX.Y.Z`）并推送。
2. 等待 Release workflow 两平台成功，确认 macOS 签名与公证、Windows 签名与更新签名清单生成通过。workflow 默认创建草稿。
3. 核对草稿产物齐全且版本一致：macOS 的 `Yomitomo-X.Y.Z-mac-arm64.dmg`、`update-darwin-arm64.json`、`yomitomo-X.Y.Z-darwin-arm64.tar.gz`（及可选 `.delta`）；Windows 的 `Yomitomo-X.Y.Z-win-x64.exe`、`update-windows-amd64.json`、`yomitomo-X.Y.Z-windows-amd64.tar.gz`（及过渡清单）。
4. 用 `CHANGELOG.md` 对应版本节替换自动生成的 Release 正文，再公开为 latest。
5. 等待 `Sync Release to R2` workflow 完成，确认新版本已同步至 `public-releases/yomitomo/` 且旧版本清理正常。
6. 执行上面的 Download Worker smoke check。
7. 在 main 执行 `pnpm deploy:cf` 部署官网，验证新版本下载链接、三语 changelog 和
   `/release-notes/{locale}/X.Y.Z.json`。官网安装包链接由桌面版本号生成，正式包可下载后再部署，
   避免新链接先指向不存在的产物。
8. 用真实已安装的上一正式版验收升级、重启以及书库和设置保留。自动化结果不替代这一项。
