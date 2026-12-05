# UI primitive boundary

- Yomitomo 已退役 Radix UI，交互 primitive 统一使用 `@base-ui/react`（单包 subpath 导入，如 `@base-ui/react/popover`）或其本地 wrapper；禁止引入 `@radix-ui/*` 或 `radix-ui`（导入由 `.oxlintrc.json` 拦截）。
- **归属**：
  - `apps/desktop/src/renderer/src/components/ui`：桌面端 wrapper（可用 Tailwind、`cn`、CVA、桌面 z-index 与 `AppTheme` CSS 变量）。
  - `packages/reader-ui/src/components/ui`：共享阅读器 wrapper，不得依赖 desktop renderer、Tailwind config、Electron 或 desktop-only 主题工具。
  - `apps/web`：无客户端框架，使用原生元素（如 `<dialog>`）和小脚本，不引入 primitive 依赖或桌面 wrapper。
- **使用原则**：已有 wrapper 或跨多处使用的 primitive，业务代码必须导入本地 wrapper 并尽量沿用既有名称与 CSS class；仅单处使用的局部 primitive 可直接导入 Base UI，出现第二处复用时提升为本地 wrapper。
