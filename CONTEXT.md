# Yomitomo Domain Glossary

## Reading Library

- **Article**: Locally owned reading item (`web`, `ebook`, `pdf`, `text`). A WeRead Book is not an Article.
- **WeRead Book**: Remotely synchronized WeRead item sitting alongside Articles in the library catalog and collections.
- **Annotation Author**: Discriminated user or agent author reference on an Annotation, Comment, or review message. Persistence labels (`agent`/`ai`) are translated at the repository boundary; do not add parallel user/agent fields.
- **Reading Progress**: Source-specific position facts (scroll for web/text, page for PDF, chapter anchor + whole-book progress for ebook). Derive common ratio via `readingProgressRatio`.
- **Reading Activity**: Dated events for stats/heatmap. Annotations, thoughts, comments, and AI contributions count on their creation local day; published distillations count on publish day; Article read activity uses `updatedAt`. Never attribute historical annotation counts to `article.updatedAt`.
- **Article Translation**: Source-bound translation for one target language and prompt version, keyed by source content identity; never mutates original Article content.
- **Library Catalog Item**: Hydrated Article or WeRead Book with one discriminated source payload; derive refs and filter types from it.

## Assistant Sessions & Legacy Executions

- **Assistant Session**: Per-(agent × Article) pi-durable conversation cache in `assistant-sessions/`. Rebuildable cache, not a source of truth, excluded from full backup.
- **Channel**: Place where readers and agents exchange messages: annotation `thread`, top-level `annotation` thoughts, or `chat` (问一问). Source of truth lives in the main DB; sessions are never the channel history.
- **Delivery**: Unseen channel messages appended to an Assistant Session with a reply request. Deleted messages arrive later as retraction notes rather than mutating history.
- **Assistant Run**: One agent processing deliveries in a fork of its Assistant Session; continues in main even if a window closes.
- **Legacy Execution Records**: Persisted `Assistant Execution Task` / `Assistant Execution Status` cover both direct generation and retired tool-loop `Assistant Runtime Task` runs; `Runtime Result` and `Annotation Retention Decision` are recorded independently.

## Chinese Product Terms

| 中文 | Code |
| --- | --- |
| 书库 | Library Catalog Item |
| 合集 | `Collection` |
| 划线 | `Annotation` |
| 想法 | `Comment` on an Annotation with no `replyTo` |
| 讨论 | `Comment` replies to a thought (`thread` Channel) |
| 助手 | `Agent` |
| 沉淀 | `AnnotationDistillation` |
| 问一问 | `ReaderChatSession` (`chat` Channel) |
| 阅读记忆 | `reading-memory` modules & IPC channels |
| 问书库 | `ReadingLibrary*`; `reading-memory:library:*` |
| 重新审视 | `ReadingReview*`; `reading-memory:review:*` |
