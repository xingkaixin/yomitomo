# Effect v4 runtime boundary

## Scope & Repository Semantics

桌面端宿主迁移至 Go 后，Effect v4 当前仅用于 `packages/core/src`，对外 API 保持 Promise，内部纯业务/提取流程可组合 Effect。

- **边界约束**：`packages/core` 不引入 `node:` 或宿主专用 API；`Effect.promise` 仅用于内部已吸收拒绝的 Promise。
- **测试语义**：测试通过 `Effect.runPromiseExit` 与 v4 `Cause` 守卫（`Cause.hasFails` / `hasDies` / `hasInterrupts`）分类原因。

## Upgrade Procedure

1. 在 `pnpm-workspace.yaml` 的 `catalog` 将 `effect` 固定为精确版本（禁用范围符与 dist-tag），由 `packages/core` 通过 `catalog:` 引用。
2. 运行 `pnpm install --lockfile-only` 并确认 `pnpm why effect -r` 仅有一个版本。
3. 核对在用 Effect 命名空间的并发、中断与 Schema 语义变化，同步更新本文。
4. 运行 `pnpm --filter @yomitomo/core test` 及 `mise run check`。
