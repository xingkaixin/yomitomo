# AGENTS.md

Yomitomo 是本地优先的 AI 伴读桌面应用（Electron 桌面端、Astro 官网、下载与遥测 Cloudflare Worker）。修改 `apps/desktop` 时同时遵循 `apps/desktop/AGENTS.md`。

## 产品红线

- 新增会让数据离开本机的请求前，先更新 `docs/product.md` 的隐私边界。
- 没有 AI、provider 或本地模型时，阅读、手动批注和关键词检索照常可用；保存不等待 AI、向量或远程调用。
- 用户的划线和想法原样保存和展示，不被 AI 或后处理改写。
- 主动的 AI 输出只由用户显式动作触发（如 @助手、问一问）；滚动和翻页不算。

## 工程取舍

- 拆分要有独立的变更原因；行数和复杂度不是拆分理由。
- 性能改动以测量为前提，用 `apps/desktop/e2e/performance` 做前后对比。
- 只写证明产品或逻辑假设的测试（用户会看到什么错误、丢失什么数据或泄露什么信息），不写实现细节、mock 调用、DOM 结构或文案样式测试；同一假设只在最贴近用户结果的一层测一次。

## 技术约束

- 共用依赖版本集中在 `pnpm-workspace.yaml` 的 `catalog`，各包通过 `catalog:` 引用；`apps/desktop/electron-native` 保持独立安装。
- 除 `apps/web` 使用 TypeScript 6（供 Astro / `@astrojs/check`）外，其余包统一使用 TypeScript 7；无明确迁移任务时不要统一。
- 官网与 Worker 通过系统全局 `cf` CLI 开发与部署，不在 workspace 安装。
- `.issues/` 是本地 issue 目录，不进 Git。

## 专题文档

改动对应领域前按需阅读，改动目标或边界时在同一 PR 同步更新：

| 任务 | 先读 |
| --- | --- |
| 新需求、AI 行为、外发数据 | `docs/product.md` |
| 模块归属、跨包依赖、数据库与密钥 | `docs/architecture.md` |
| 领域术语与中文产品词映射 | `CONTEXT.md` |
| 批注、想法、讨论和助手回复链路 | `docs/annotation-data-flow.md` |
| main、`packages/ai`、`packages/core` 中的 Effect | `docs/effect-v4-runtime.md` |
| renderer 状态归属与窗口订阅 | `docs/renderer-state.md` |
| UI primitive 与桌面端样式归属 | `docs/ui-primitives.md`、`docs/desktop-style-ownership.md` |

## 门禁

本地快速循环用 `mise run check:fast`（或 `pnpm test:changed`）；推送前用 `mise run check`（等价顺序见 `mise.toml`）。无图形环境 Linux 通过 `xvfb-run -a mise run check` 运行。
