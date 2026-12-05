# Effect v4 runtime boundary

## Scope & Repository Semantics

Effect v4 仅用于 `apps/desktop/src/main`、`packages/ai/src`、`packages/core/src`，对外 API 保持 Promise，内部工作流直接组合 Effect。

- **HTTP / Worker 边界**：外部 JSON（provider、models.dev、微信读书网关、embedding worker 响应）保持 `unknown`，先用 `Schema.decodeUnknownEffect` 校验再映射领域错误，区分类型失败与 defect。
- **取消与中断**：`Effect.tryPromise` 将运行时 `AbortSignal` 传给底层 fetch / pi-ai；`Effect.callback` 必须返回幂等清理 Effect；双语翻译会话取消会中断活跃请求并阻止排队块启动，已开始的写入先完成再推进删除。
- **并发与顺序**：微信读书详情拉取失败中断兄弟请求，只有完整响应才进持久化队列；写入事务在持锁前校验凭据引用，若中途换钥/删钥以 `WEREAD_CREDENTIAL_CHANGED` 拒绝，防止串写旧账号书籍。图片抓取用 `Effect.forkChild(..., { startImmediately: true })` + `Semaphore` 限并发，并用 `ensuring` 完成 commit turn `Deferred`。
- **后台生命周期**：主进程周期任务归属 `Scope`，使用 `Schedule.spaced`（完成后再间隔）避免重叠；仅在 SQLite 读写瞬间持短租约；关闭/恢复数据库时中断等待并 join 在途租约。
- **投影与语义索引**：证据投影器使用容量 1 的 sliding 唤醒队列（无轮询，按最早重试时间休眠），全表清理/回填仅在启动、还原和手动重建执行；embedding worker 按 `query > document` 优先级队列调度，单次请求取消不重启健康 worker，失败/超时/销毁经单一 exit finalizer 等待 OS 退出后再推进队列。
- **语义约束**：`Effect.promise` 仅用于内部已吸收拒绝的 Promise；测试通过 `Effect.runPromiseExit` 与 v4 `Cause` 守卫（`Cause.hasFails`/`hasDies`/`hasInterrupts`）分类原因。

## Upgrade Procedure

1. 在 `pnpm-workspace.yaml` 的 `catalog` 将 `effect` 与 `@effect/vitest` 固定为完全一致的精确版本（禁用范围符与 dist-tag），各包通过 `catalog:` 引用。
2. 运行 `pnpm install --lockfile-only` 并确认 `pnpm why effect -r` 仅有一个版本。
3. 核对在用 Effect 命名空间的并发、中断与 Schema 语义变化，同步更新本文。
4. 运行针对性 runtime 测试及 `mise run check`。
