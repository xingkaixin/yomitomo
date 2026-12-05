# 批注、想法与 AI 数据流

记录 Web、EPUB、PDF 共享的批注持久化与助手回复边界；临时高亮不是事实来源。

## 事实来源与作者解析

- `ArticleRecord.annotations` 是阅读器批注事实来源；`Comment.replyTo` 为空表示顶层想法，否则指向同批注父评论。
- SQLite 与 `article:get` 只保存作者身份字段（`agentId`/`userId`），不内联头像；renderer 用 store 的用户资料与全部助手（含已停用和审阅助手）解析头像，避免 IPC 负载随批注数线性放大。
- 三种阅读器只共享“选区 → 可恢复 `TextAnchor`（含 `exact`、可恢复位置与高亮 box）”契约，不共享几何实现。无法稳定定位时不创建批注；EPUB 建锚/恢复在空白折叠匹配失败时会去空白二次匹配并按前后文消歧。

## 用户写入与删除链路

- `packages/reader-ui` 批注组件只通过回调发出意图，不直接访问 Electron API。
- `useSourceAnnotations()` 先调用细粒度持久化 IPC（单批注/单评论 upsert 或 delete，不回退整篇 `article:save`），成功后再基于最新 `annotationsRef` 和 main 返回的 `updatedAt` 更新 state；**持久化失败不改 state，调用方必须保留用户输入**。
- 删除批注会删除整条 thread 并软删除相关阅读记忆；删除评论删除其子树并软删除相关阅读记忆。
- 评论包含 `@助手` 时先保存用户评论再投递助手，模型失败绝不回滚用户内容。

## 最小化讨论窗口边界

- 讨论窗口最小化通过原生适配收起为阅读器正文视口内胶囊（`viewportOverlay`），不调用系统 `minimize()`，保留未发输入与回复订阅；停靠角仅保存在当前阅读器会话内，不写 DB 或设置。
- 过渡截图与测量仅存内存，结束或卸载即清理；超时或不可见时直接切换，不卡在交接态。

## 助手回复、引用与沉淀审阅

- 讨论回复（`thread`）、划线下追加助手想法（`annotation`，不写成用户想法、划线仍归用户）与问一问（`chat`）均经 `assistant:deliver` 投递。多 agent 并行互不覆盖；main 事务内校验父评论仍属同批注再落库，父评论已删时保留用户未发输入。
- 一次回复跨多条消息时拼接本轮全部文本，不覆盖前文；工具调用只存工具名与成败标签。
- 助手回复和沉淀审阅中的段落/讨论引用在展示或落库前转为站内可回溯链接（`#passage:`、`#discussion:`）；`article:get` 仅在返回时用本地正文缓存修正旧助手回复展示，**绝不改写历史 DB 记录，也不转换用户输入或草稿匹配用的 `targetText`/`insertAfterText`/`draftTargetText`**。
