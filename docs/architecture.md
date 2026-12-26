# 架构概览

本文记录跨模块边界、依赖方向、事实来源和已定架构决策。产品取舍见 `docs/product.md`，专题细节见对应专题文档。

## 运行单元与包依赖

- **desktop main**：SQLite、文件、系统 keyring、IPC handler、LLM 调用、导入、微信读书同步、阅读记忆后台任务、更新。
- **desktop preload**：通过 `contextBridge` 暴露唯一 `yomitomoDesktop` API，所有窗口共用。
- **desktop renderer**：界面与临时状态，不直接访问 Node、文件或密钥。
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

- renderer 窗口启用 `sandbox`、`contextIsolation`、关闭 `nodeIntegration`。窗口分主窗口、批注窗口（讨论/沉淀复用）、临时独立 session 隐藏导入窗口，以及用户显式触发的可见浏览器抓取窗口（`persist:yomitomo-article-import`，无 preload，拒绝权限与新窗口，通过 isolated world 操作栏由用户确认抓取，可在设置中清除登录态）。
- 微信读书网页版以全局唯一 `WebContentsView` 挂载在主窗口，使用 `persist:weread-reader` 无 preload，仅全屏时放行 `POST /web/book/read`，顶层导航限定 `https://weread.qq.com`；顶层模态弹窗打开时通过 `weread:set-reader-bounds(null)` 临时隐藏。
- invoke channel 由 descriptor 声明路由、允许窗口角色和 Zod 校验；角色表按类型穷尽，默认拒绝。main 执行顺序固定为：**发送方检查 → 应用锁检查 → 参数校验 → handler**。
- 应用锁定时 main 关闭全部批注窗口、关闭微信读书内嵌视图并取消活跃网页导入（含关闭可见浏览器抓取窗口）；窗口销毁取消其流式请求。写入 patch 广播给其他窗口，不回发发起窗口。

## 数据、事实来源与密钥

- **SQLite 是唯一持久化事实来源**，迁移只升不降（`minReaderLevel`）。renderer state、pending 占位、临时高亮都不是事实来源。
- **原始数据与派生数据分离**：文章、批注、评论、复审历史是原始数据；FTS、投影、向量与语义状态可随时清空重建，不触碰原始数据。
- **正文与元数据分表**：大字段存 `article_bodies`，`articles` 仅留元数据与进度，避免每次进度更新重写数 MB 行。
- **密钥不进数据库**：API key 与 OAuth 凭据存系统 keyring，DB 仅存引用；引用为空不回退推导条目；完整备份清除引用，不含 keyring、本地模型与日志；隔离运行（`YOMITOMO_USER_DATA_DIR`）使用 `.isolated` keyring 服务名。
- **文章写入与阅读记忆镜像有意非原子**：写入时镜像在事务外执行，失败只记警告不回滚；删除在同一事务内完成。
- **微信读书同步**：共主进程队列串行提交快照；客户端运行期跟随 `upgrade_info.latest_version`，开发期用 `pnpm --filter @yomitomo/desktop weread:check` 核对基线与快照。

## 阅读器、AI 与异步边界

- MyGo 的开发入口 `-native-reader=latest` 或 `-native-reader=<文章 ID>` 仅预览纯文本文章。`apps/desktop/internal/reader` 用 MyGo 控件排版，构建时从桌面主题、图标和本地化资源生成 `native-reader.json`。宿主复用原有 SQLite 写入和窗口事件，返回阅读库时才创建 WebView。默认启动和打包版仍用 React 阅读器。
- Web/EPUB/PDF 只共享“选区产出可恢复锚点”契约，source 差异止于各自 adapter，不为减重复合并总控 hook。
- 所有 LLM 调用经 main + `@yomitomo/ai`。讨论/想法/问一问/沉淀审阅跑在 `assistant-sessions/`（pi-durable，可重建缓存，不进备份）；正文不放进 system prompt，由工具按可读范围（选区章末或当前阅读进度）按需读取；同一 agent 多频道并行 fork，同频道再投递 steer；批注 AI 输出以评论写入已有批注，助手不生成新锚定批注。
- 阅读记忆混合关键词与语义检索，无模型/无 provider 时降级不阻断；保存不等待投影或远程 AI；总开关 `apps/desktop/src/reading-memory-release.ts` 同时控 UI、IPC 与后台任务。
- Effect v4 仅用于 main 编排、`packages/ai`、`packages/core`，对外保持 Promise；后台任务归属 main 进程 runtime，退出时中断并等待释放 DB。

## 已定架构决策

- **持久化转换集中在 `src/main/store`**：不因行数拆分。
- **性能观测不进默认测试**：放 `apps/desktop/e2e/performance`，使用隔离数据，不设机器相关阈值。
- **批注卡片不做虚拟化、不用 `content-visibility: auto`**：实测估算高度与滚动脚本开销会造成卡片跳动与性能回退；引入视口挂载前必须用测量证明。
- **书库查询按路径分策略**：默认无筛选浏览走 `articles_updated_at_idx` Top-K 快路径；带搜索/筛选保留 `filtered_candidates as materialized` 避免大库重复扫描。
- **PDF 双语翻译首版限定单栏文本型**：按页与内容哈希复用缓存，overlay 用 `pointer-events: none`；无文本层扫描件拒绝翻译并提示。
