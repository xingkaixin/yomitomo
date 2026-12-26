# Desktop AGENTS.md

作用于 `apps/desktop`，同时遵循根目录 `AGENTS.md`。

## 模块边界

- renderer 设置业务放 `src/renderer/src/settings`，通用外壳与工具放 `src/renderer/src/shell`；桌面端可复用的阅读器 UI/hooks 放 `packages/reader-ui/src`，不要把宿主专用逻辑放进共享包。
- 桌面端原生宿主用 Go + MyGo 实现（`cmd/yomitomo`、`internal/`），本地向量推理桥放 `native/yomitomo-embed`（Rust `ort` + `tokenizers`），通过 `src/mygo/mygo-bridge.ts` 挂载现有 React 渲染层。
- 微信读书同步逻辑放 `internal/weread` 与 `internal/store/weread.go`，共享包仅放协议类型。
- `src/renderer/src/vendor/foliate-js` 是自维护 fork（不跟随上游、lint 跳过）；改动后在同目录 `UPSTREAM.md` 的 Local changes 中记录。

## 数据与凭据

- 数据库结构维护在 `internal/store/db.go`，保持与历史 Electron SQLite Schema 向前兼容，不破坏现有用户数据与索引。
- 新写入的 API key 与 OAuth 凭据存系统 keyring（`internal/secrets`），SQLite 只存引用；不为新流程写入明文列。

## IPC 与状态更新

- 新增 invoke channel 在 `src/ipc/desktop-ipc-contract-fragments.ts` 或领域 descriptor 中声明 `desktopIpcInvoke(...)`，经 `src/ipc-contract.ts` 导出；事件 channel 独立维护在 `src/ipc-contract.ts` 事件 map，不混入 invoke map。
- 高频文章写入返回局部 `ArticleStorePatch`，跨窗口同步用 `article:patched`；`store:updated` 仅用于全量替换。`store:get` 与 `settings:save` 返回不含文章摘要的快照（列表走书库分页）；设置项保存返回对应切片 patch。
- renderer 经统一的 article store commit/apply 入口合并受影响文章；状态与订阅规则见 `docs/renderer-state.md`。

## UI 与反馈

- 图标优先按需导入 `@hugeicons/react` 与 `@hugeicons/core-free-icons`，不用 wildcard import；品牌和自定义 SVG 保持独立。
- 新增 UI 必须复用 `AppTheme` 语义 CSS 变量，不在组件或 CSS 中写死核心色；确需新增语义时同步扩展亮/暗两套主题。
- renderer 图片按最大显示尺寸 2× 存 WebP，不放原图。
- 应用内反馈音效统一经 `src/renderer/src/sound/app-sound-effects.ts` 注册播放（结合 MP3 拟音与 `@yomitomo/shared` Web Audio 实时合成），遵循统一音效开关与音量；除灵动岛提醒/错误提示外，其余动作音效仅在成功后触发，取消/失败不播；唯一例外是 `onboarding-music.ts` 的开场循环 BGM（仍遵循音效开关与音量）。
