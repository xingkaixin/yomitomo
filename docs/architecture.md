# 架构概览

本文记录跨模块边界、依赖方向、事实来源和已定架构决策。产品取舍见 `docs/product.md`，专题细节见对应专题文档。

## 运行单元与包依赖

- **desktop 宿主**（`apps/desktop/internal/host`）管理窗口、文件、系统 keyring、IPC、导入、微信读书同步、更新和后台任务。SQLite 读写归 `internal/store`。
- **React 界面** 由 MyGo 的 `mygo://localhost` 加载，`src/mygo/mygo-bridge.ts` 暴露 `window.yomitomoDesktop`。组件不直接访问文件或密钥。
- **原生界面** 的书库、设置、更新与搜索归 `internal/native`，正文、批注、讨论与问一问归 `internal/reader`。默认启动、正式包与只读快照均直接运行原生界面；传入 `-web` 可显式切回 React 兜底界面。
- **`apps/web`**：Astro 官网、文档、changelog 与更新说明 JSON；**`apps/download`**：R2 优先 + GitHub Release 回退分发；**`apps/telemetry`**：匿名 heartbeat 与阅读记忆计数。

```text
shared ← core ← ai
           ↖
            reader-ui
desktop → shared, core, ai, reader-ui
telemetry → shared
web → shared
```

- 依赖严格单向：`shared` 不依赖 workspace 包；`core`、`reader-ui` 不依赖 `ai`。
- `packages/*` 不引入 `electron` 和 `node:` 模块；`shared`/`core`/`ai` 不依赖 React；`reader-ui` 不依赖 desktop renderer 或 desktop-only 主题工具。
- 归属顺序：协议类型与底层纯函数 → `shared`；无 UI/IO 业务规则 → `core`；模型调用与 prompt → `ai`；可复用阅读器 UI → `reader-ui`；其余留 `desktop`。

## 进程、窗口与 IPC 边界

- React 经 `DesktopIPC.Invoke` 调用宿主，原生界面经 `invokeNative` 进入同一个 `dispatch`。宿主检查数据维护状态和应用锁，再分发给领域 handler。写入后通过 `article:patched` 或 `store:updated` 通知其他 React 窗口。
- 主窗口与讨论、沉淀窗口分别管理焦点和显示状态。锁定时隐藏原生批注窗口，解锁后恢复未发内容。React 路径关闭批注窗口。
- 网页导入使用不受信任的 WebView。隐藏抓取使用独立临时会话，退出时清除数据。可见抓取使用 `yomitomo-article-import`，用户可在设置中清除登录态。
- 微信读书在线阅读使用独立的 `weread-reader` 会话，顶层导航限定在阅读页，外部链接交给系统浏览器。书架、同步笔记和导出不需要加载微信读书网页。

## 数据、事实来源与密钥

- **SQLite 是唯一持久化事实来源**，迁移只升不降（`minReaderLevel`）。renderer state、pending 占位、临时高亮都不是事实来源。
- **原始数据与派生数据分离**：文章、批注、评论、复审历史是原始数据；FTS、投影、向量与语义状态可随时清空重建，不触碰原始数据。
- **正文与元数据分表**：大字段存 `article_bodies`，`articles` 仅留元数据与进度，避免每次进度更新重写数 MB 行。
- **密钥不进数据库**：API key 与 OAuth 凭据存系统 keyring，DB 仅存引用；引用为空不回退推导条目；完整备份清除引用，不含 keyring、本地模型与日志；隔离运行（`YOMITOMO_USER_DATA_DIR`）使用 `.isolated` keyring 服务名。
- **文章写入与阅读记忆镜像有意非原子**：写入时镜像在事务外执行，失败只记警告不回滚；删除在同一事务内完成。
- **微信读书同步**：共主进程队列串行提交快照；客户端运行期跟随 `upgrade_info.latest_version`，开发期用 `pnpm --filter @yomitomo/desktop weread:check` 核对基线与快照。

## 阅读器、AI 与异步边界

- 默认原生桌面由 MyGo 直接排版纯文本、Markdown、保存的网页正文（含外链图片异步加载与常见 HTML 标签）和 EPUB。`internal/pdfium` 加载 PDFium WASM，按页绘制 PDF。遇到极少数无法可靠呈现的内容（如 MathML、嵌套表格）或无法恢复的旧锚点，宿主按需为该文档创建 React 阅读器，返回书库时销毁 WebView。只读快照同样从原生界面启动。
- `-native-reader=latest` 或 `-native-reader=<文章 ID>` 仅用于开发期单独验证阅读器，返回时进入 React 书库。启用应用锁时直接正常启动验证完整流程。
- 在 `apps/desktop` 运行 `pnpm build` 后，可用 `CGO_ENABLED=0 go run -tags mygo_nowebview ./cmd/yomitomo` 检查本地流程是否依赖 WebView。隔离书库的设置见 [隔离运行说明](../README_zh.md#在隔离目录中运行原生桌面端)。
- Web/EPUB/PDF 只共享“选区产出可恢复锚点”契约，source 差异止于各自 adapter，不为减重复合并总控 hook。
- 两套界面的讨论、想法、问一问和沉淀审阅共用 `internal/assistant` 和 `internal/llm`。正文由工具按可读范围（选区章末或当前阅读进度）按需读取。批注 AI 输出以评论写入已有批注，助手不生成新锚定批注。
- 阅读记忆混合关键词与语义检索，无模型或 provider 时降级。保存不等待投影或远程 AI。

## 已定架构决策

- **持久化转换集中在 `apps/desktop/internal/store`**：不因行数拆分。
- **性能观测不进默认测试**：使用隔离数据，不设机器相关阈值。
- **批注卡片不做虚拟化、不用 `content-visibility: auto`**：实测估算高度与滚动脚本开销会造成卡片跳动与性能回退；引入视口挂载前必须用测量证明。
- **书库查询按路径分策略**：默认无筛选浏览走 `articles_updated_at_idx` Top-K 快路径；带搜索/筛选保留 `filtered_candidates as materialized` 避免大库重复扫描。
- **PDF 双语翻译首版限定单栏文本型**：按页与内容哈希复用缓存，overlay 用 `pointer-events: none`；无文本层扫描件拒绝翻译并提示。
