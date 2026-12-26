<p align="center">
  <img src="assets/yomitomo-logo.webp" alt="Yomitomo logo" width="120" />
</p>

# Yomitomo

Yomitomo 是一个本地优先的 AI 伴读桌面应用。桌面端负责网页文章、EPUB/AZW3/MOBI 电子书与 PDF 导入、阅读库、批注、评论、批注沉淀、阅读问答、微信读书同步、LLM provider 管理和阅读助手。Astro 官网负责产品介绍、下载入口、中英日三语文档和社交预览。

当前可以从 [yomitomo.app](https://yomitomo.app) 或 [GitHub Releases](https://github.com/xingkaixin/yomitomo/releases) 下载 macOS Apple Silicon 和 Windows x64 安装包。项目仍处于 early alpha 阶段。

## 核心能力

- 网页文章导入：从 URL 抽取正文、标题、作者、站点信息和图片。
- 电子书导入与阅读：导入本地 EPUB、AZW3 和 MOBI 文件，保存章节、封面和原始电子书文件。
- PDF 导入与阅读：导入本地 PDF 文件，支持目录、选区、高亮和批注。
- 桌面阅读器：目录、字号、宽度、高亮、全文搜索、阅读问答、悬浮工具栏、双侧笔记栏、选区快捷键、方向键翻页和批注导航；网页文章支持双语翻译，电子书支持章节级双语阅读，单栏 PDF 支持按页翻译。
- 文本批注：高亮、批注类型、想法线程、讨论评论、沉淀发布和 `@助手` 触发；可编辑自己的想法、为单条划线换色，并将笔记与沉淀导出为 Markdown；讨论与沉淀支持动效与音效反馈（可在设置中开关）。
- 阅读助手：在讨论中 `@助手`、让助手在划线下追加想法，或在阅读问答里就文章提问。助手按需读取前后文，回复里的引用链接到对应段落。
- 微信读书同步：配置 API key 后同步书籍笔记、想法和阅读统计；可在 Yomitomo 内打开微信读书网页版，回看划线原文。
- 阅读库：集中管理网页文章、电子书、批注、评论和原文链接；支持拖入文件导入，按阅读状态排序与筛选。
- 沉淀库：把已发布的沉淀汇总到一个可搜索的只读列表，显示来源上下文并可跳回原始批注。
- 阅读记忆：本地多语言向量模型为划线、想法、讨论和已发布的沉淀建立索引，用于阅读中关联、问书库和重新审视。AI 给出的每条主张都引用已保存的记录，并能跳回原文。
- 界面与主题：中、英、日三语界面，以书架和合集木箱展示阅读库，支持亮色、暗色和跟随系统。
- 应用更新与数据管理：检查更新、查看版本更新说明、打开数据目录、查看日志，完整备份和还原数据库、电子书与 PDF 原文件及 PDF 缩略图；完整备份不包含 API Key。macOS 安装包经签名与公证。
- 阅读统计：按文章、批注和讨论生成本地阅读趋势。
- 本地优先的阅读隐私：阅读内容、书名、批注、文件路径、AI 对话和 provider API key 保存在本机；匿名应用、版本与系统指标默认每天最多发送一次，可在设置中关闭。

## 示例

### Electron 桌面端

![Yomitomo Electron 桌面端](apps/web/public/assets/cn-reader.webp)

## 项目结构

```text
apps/desktop       MyGo 桌面端，包含 Go 宿主、原生界面预览和 React 界面
apps/web           Astro 产品官网，包含 landing page、下载入口、SEO 和静态产品图
apps/download      Cloudflare Worker，负责 download.yomitomo.app 和自动更新资源代理
apps/telemetry     Cloudflare Worker，接收桌面端匿名 heartbeat 并写入 Analytics Engine
packages/ai        LLM provider 调用、模型输入预算和 AI 生成链路
packages/core      业务核心逻辑，包括批注、评论、阅读统计、EPUB/PDF 索引和阅读器 DOM 纯逻辑
packages/reader-ui 桌面阅读器 React UI、样式、工具和 hooks
packages/shared    共享类型、provider preset、agent preset、ID、哈希、文本锚定、PDF 和微信读书协议类型
assets             项目静态资源
```

## 技术栈

- 包管理器：`pnpm@12.x`
- 构建编排：Turbo
- 语言：Go、TypeScript，ESM
- 桌面端：MyGo（Go 原生 WebView 宿主）、React 19、Vite 8、Tailwind CSS 4
- 官网：Astro 7、React 19、Vite 8、Tailwind CSS 4
- 本地数据库：SQLite（MyGo sqlite 插件）
- 测试：Vitest、Go `testing`
- Lint / Format：通过 Turbo 运行 oxlint、oxfmt

## 从源码运行

### 环境准备

- Go 1.27.5（仓库根目录 `mise.toml` 统一管理 Go、Node.js、pnpm 版本）
- Node.js 24
- pnpm 12

安装依赖：

```bash
pnpm install
```

### 运行桌面端

```bash
pnpm --filter @yomitomo/desktop dev
```

桌面端启动后会：

- 开发时使用系统临时目录下的可写沙盒。首次启动会复制已有的 Electron 开发数据库。正式包继续使用 `@yomitomo/desktop` 的数据目录。
- 提供用户、provider、助手、阅读库、统计和日志视图。
- 支持从阅读库导入网页 URL、本地 EPUB/AZW3/MOBI 文件或本地 PDF 文件。

### 预览原生桌面端

从仓库根目录运行以下命令，在单独的目录里用空书库体验 MyGo 原生界面。

```bash
cd apps/desktop
pnpm build
profile=$(mktemp -d)
YOMITOMO_USER_DATA_DIR="$profile" CGO_ENABLED=0 go run ./cmd/yomitomo -db="$profile/yomitomo.sqlite" -native
```

再次启动时使用同一个 `profile` 目录即可保留书籍、偏好和笔记。要使用现有开发书库，可直接运行 `CGO_ENABLED=0 go run ./cmd/yomitomo -native`。开发数据库是副本，导入文件和偏好可能与 Electron 开发版共用目录。

原生预览包含书库、搜索、设置、讨论、AI 对话和阅读器，支持纯文本、Markdown、已保存的网页文章、EPUB 和 PDF。抓取网页和在线阅读微信读书时会按需打开 WebView。遇到无法可靠排版或定位已有划线的文档，应用会打开 React 阅读器，返回原生书库时释放 WebView。

要验证本地阅读可以完全脱离 WebView，在上面的 `go run` 后紧接着加上 `-tags mygo_nowebview`，保留 `-native`。这个测试版本不包含浏览器组件，无法在浏览器中抓取网页、在应用内打开微信读书或回退到 React 阅读器。

预览参数仅在开发版生效。默认启动、正式包和只读快照仍用 React。单独测试阅读器时，可将 `-native` 换成 `-native-reader=latest`（最近更新的纯文本文章）或 `-native-reader=<文章 ID>`。这个快捷入口要求应用锁未启用，退出正文后返回 React 书库。

### 运行官网

```bash
pnpm --filter @yomitomo/web dev
```

用官网开发服务预览 landing page、下载链接、SEO 元信息和产品静态图。

### 打包发布产物

从仓库根目录打包默认发布产物：

```bash
pnpm make
```

`pnpm make` 会生成 macOS arm64 桌面端 `.app` 与 `.dmg`，产物输出到 `apps/desktop/build/darwin-arm64`。

也可以按目标单独打包：

```bash
pnpm make:app:mac-arm
pnpm make:app:win-x64
```

`pnpm make:app:win-x64` 会生成 Windows x64 NSIS 安装包，产物输出到 `apps/desktop/build/windows-amd64`。公开分发前需要按发布渠道配置 macOS 签名、公证和 Windows 签名策略。

标签发布工作流仍使用 Electron 打包命令。MyGo 签名、过渡包和更新清单见[升级指南](apps/desktop/UPGRADE_FROM_ELECTRON.md)。

### 本地阅读和 AI 配置

1. 启动桌面端。
2. 在「供应商」页创建 LLM provider，填写 base URL、API key 和模型名。
3. 在「助手」页创建批注助手或审核助手，并关联 provider。
4. 在「阅读库」导入网页 URL、本地 EPUB/AZW3/MOBI 文件或本地 PDF 文件。
5. 打开文章、电子书或 PDF，选中文本划线并写想法；在讨论里 `@助手` 邀请助手参与。
6. 如需同步微信读书，在「设置」里配置微信读书 API key 后同步笔记和阅读统计。

### 同时启动 workspace 开发任务

```bash
pnpm dev
```

`pnpm dev` 会通过 Turbo 启动各 workspace 的开发任务。

## 常用命令

```bash
pnpm dev:app
pnpm dev:web
pnpm lint
pnpm lint:fix
pnpm format
pnpm format:check
pnpm typecheck
pnpm test
pnpm build
```

## 数据

- 桌面端通过 SQLite 保存用户、provider、助手、文章、PDF 元数据、微信读书同步数据、批注、评论和阅读进度。
- provider API key 通过系统 keyring 保存，数据库只保留 key 引用和 provider 配置。
- 从网页 URL 导入文章时，桌面端会读取目标页面内容并生成本地文章记录。
- 从本地导入 EPUB、AZW3 或 MOBI 电子书时，桌面端会保存原始电子书文件、章节索引和本地文章记录。
- 从本地导入 PDF 时，桌面端会保存原始 PDF 文件、页面信息和本地文章记录。

## 分层约定

- `packages/shared` 放共享类型、provider preset、agent preset、ID/哈希、文本锚定、PDF 和微信读书协议类型。
- `packages/core` 放批注、评论、阅读统计、EPUB/PDF 索引和阅读器 DOM 相关纯逻辑。
- `packages/ai` 放 pi-ai provider 调用、单次生成运行时、模型输入预算、助手与沉淀审阅提示词、翻译和阅读记忆判断。
- `packages/reader-ui` 放桌面阅读器 React UI、样式、工具和 hooks。
- `apps/desktop/cmd` 与 `apps/desktop/internal` 放 MyGo 宿主、SQLite store、系统密钥库、LLM 调用、文章/电子书/PDF 导入、微信读书同步、阅读记忆引擎和日志。
- `apps/desktop/src/renderer/src/reading-library`、`apps/desktop/src/renderer/src/reading-stats`、`apps/desktop/src/renderer/src/settings`、`apps/desktop/src/renderer/src/shell` 和 `apps/desktop/src/renderer/src/source` 分别放桌面端阅读库、统计、设置、应用外壳/日志 UI，以及 Web/EPUB/PDF 阅读器界面。
- `apps/web/src` 放 Astro 官网页面、产品轮播和全局样式，下载链接从 `apps/desktop/package.json` 的版本号生成。
- `apps/download/src` 放 Cloudflare Worker，为 `download.yomitomo.app` 提供基于 Cloudflare R2（缺失时回退 GitHub Release）的安装包、更新 manifest 和 blockmap 分发。
- `apps/telemetry/src` 放 Cloudflare Worker，接收桌面端匿名 heartbeat 并写入 Analytics Engine。

## 提交前检查

`mise run check` 是 canonical 门禁，CI 把同一组命令拆到并行 job 执行：

```bash
mise run check
```

本地快速循环使用：

```bash
mise run check:fast
```

完整门禁展开为：

```bash
pnpm lint
pnpm format:check
pnpm typecheck
pnpm test
pnpm build
pnpm test:app:e2e:from-dist
```

无图形环境的 Linux 通过 Xvfb 运行完整门禁：

```bash
xvfb-run -a mise run check
```

## 开源许可证

Yomitomo 使用 [MIT](LICENSE) 许可证发布。

Copyright 2026 Yomitomo contributors.

第三方生产依赖和 vendored 组件的许可证清单见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。用以下命令重新生成清单：

```bash
pnpm licenses:generate
```
