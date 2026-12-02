# Effect v4 runtime boundary

## Scope

The production inventory is the set of Effect APIs imported under `apps/desktop/src`, `packages/ai/src`, and
`packages/core/src`. It describes APIs the repository actually uses; it is not a checklist of every
Effect v4 breaking change. AI runtime operations use direct Effect composition and named boundaries;
provider and models.dev HTTP boundaries decode unknown JSON with `Schema.decodeUnknownEffect` before
domain mapping.

WeRead library synchronization composes the client's Effect operations directly. Bounded detail
loading interrupts sibling requests on failure before the serialized snapshot queue advances;
only a complete authoritative response reaches persistence. The gateway envelope is decoded with
Schema before endpoint-specific validation and mapping. Library and single-book syncs capture the
account's credential ref before reading the key; their write transactions reject with
`WEREAD_CREDENTIAL_CHANGED` when the ref no longer matches, so a key replaced or removed mid-sync
cannot write the previous account's books.

Bilingual translation composes generation effects inside a bounded three-block workflow. Session
AbortSignals interrupt active provider requests and prevent queued blocks from starting. Expected
per-block failures remain isolated; segment writes already in progress finish before the session
queue advances to deletion. The public Promise API remains available for other callers.

Main-process recurring tasks belong to a Scope and use Schedule.spaced after each completed pass,
so slow work cannot overlap the next pass. The evidence projector uses a sliding one-item wakeup
queue: explicit requests preempt idle waits and coalesce while a batch runs. It does not poll:
writers that queue projection jobs request a run, and between runs the worker sleeps until the
earliest persisted retry time. Orphan cleanup and backfill scan whole tables, so they run only at
startup, after a database restore, and on manual rebuild. Shutdown interrupts waits, joins in-flight
database leases, and closes the queue. Persisted projection jobs, retry timestamps, and
database-generation checks remain authoritative. Timing and Promise-boundary tests retain their
Vitest timer fixtures; `@effect/vitest@4.2.0` is pinned alongside the runtime.

Embedding requests use a priority queue (`query` ahead of `document`) with Deferred responses and
Effect timeouts. Aborting a queued or in-flight request rejects only that caller without restarting
the worker; a single exit finalizer recycles failed, timed-out, or disposed workers and waits for
the operating system's exit event before advancing the queue. Disposal fails queued requests, joins
the active request fiber, cancels the idle timer, and waits for pending exit. Successful requests
reset a one-minute idle timer once the queue drains; idle native exit is joined before an incoming
request starts a fresh worker.
Worker responses are decoded with Schema before checking request identity, vector dimensions,
finite values, and normalization. Idle workers retain their bounded graceful-disposal handshake.

Semantic indexing shares one embedding service per model installation (`internalId` and directory)
and owns its scheduled and active fibers in a Scope. Interruption aborts the background batch and
joins database leases before a query proceeds, while maintenance and disposal dispose all embedding
services and wait for native exit.
Queries remain serialized; committed vectors, source snapshots, generation checks, and model
activation still govern recovery. Batches read missing vectors with a keyset cursor over evidence
ids; reaching the end triggers one pass from the start, and activation then stops the loop until the
projector reports changed evidence or an explicit reconcile, such as download completion.
Continuation batches use a positive timer delay so pauses and queries can preempt the next batch,
matching Node's previous zero-delay timer behavior.

The inventory includes both root and subpath imports.

## Runtime semantics

The `4.1.5` to `4.2.0` source comparison covers every production namespace above and the
internal runtime implementations. The API inventory and signatures remain compatible. `Deferred`,
`Fiber`, `Queue`, and `Semaphore` wait paths now suspend via internal `callbackNoSignal` with
supervisor `blockedOn` metadata, and `Queue.take` is a dedicated primitive that still delivers an
available message in the same fiber step. `Semaphore` adds optional wait-span instrumentation and
`isSemaphore` without changing permit ordering or release semantics. `Effect.fn` adds an opt-in
`captureStackTrace: false` option while keeping default behavior unchanged. `Schema` removes
built-in `toCode` code-generation annotations without changing `Schema.decodeUnknownEffect`
decoding. `@effect/vitest` updates nested `layer` blocks to coordinate build and cleanup via
`aroundEach` hooks and memoized block layers.

The `4.1.4` to `4.1.5` source comparison covers every production namespace above and the
internal runtime implementations. The API inventory and signatures remain compatible. Exiting
fibers now mark themselves uninterruptible while waiting to interrupt child fibers, and `raceAll`
registers each child before its first evaluation step so immediate settlements still interrupt
losers. `Queue` defers finalization notifications when a closing queue delivers its final item so
a waiter cannot interrupt the taking fiber mid-delivery. `Effect.all` on records, structural
equality/hashing, and `Schema.encodeKeys` now enumerate own enumerable string and symbol keys.
The `@effect/vitest` source is unchanged.

The `4.1.3` to `4.1.4` source comparison covers every production namespace above and the
internal runtime implementations. The production API sources and concurrency runtime are unchanged.
Upstream TestClock now preserves the caller's interruption mask while scheduling its warning fiber.
This keeps uninterruptible finalizers running through every sleep and cleanup step.
The `@effect/vitest` source is unchanged. JSON Schema import and code-generation changes and
the generated OpenRouter schema changes affect APIs outside the production inventory.

The `4.1.1` to `4.1.3` source comparison covers every production namespace above and the
internal runtime implementations. The API inventory and signatures remain compatible. A race now
interrupts its losers as soon as a winner settles, so the evidence projector's `Queue.take` can no
longer dequeue a wakeup after losing `Effect.timeoutOption` and drop it. Sliding queues with a
positive capacity behave as before. Schedule fixes touch `cron`, `fixed`, and `windowed`, not
`Schedule.spaced`. Schema struct decoding requires an own property only for keys that exist on
`Object.prototype`.

The `4.1.0` to `4.1.1` source comparison covers every production namespace above and the
internal runtime implementations. The API inventory and signatures remain compatible. A finished
fiber now drops its cached span, so ended spans can be collected. `Equal` and `Hash` only honor a
function under their symbols; parsed JSON carrying those keys is hashed as data. The BigDecimal
scale limit affects a Schema outside the production inventory.

The `4.0.3` to `4.1.0` source comparison covers every production namespace above and the
internal runtime implementations. The API inventory remains compatible; `Effect.fn` only gains
`{ self }` overloads. A cause with both a defect and a typed failure now counts as a defect:
`Effect.catch` no longer recovers it, and exit finalizers and concurrent `Effect.forEach` convert
the failures to defects. `Effect.mapError` maps every failure and keeps other reasons.
`Effect.repeat` no longer preserves mixed failure/interruption causes; repository repeats have
no typed errors. Semaphore newcomers no longer overtake queued requests that fit, and
`Effect.forkIn` never starts work in a closed Scope. Decoding of the Schemas used here is unchanged.

The `4.0.0` to `4.0.3` source comparison covers every production namespace above and the
internal runtime implementations. The API inventory and signatures remain compatible.
`Queue.take` now delivers dequeued results in the same fiber step to avoid message loss on
interruption. Fibers preserve Node async context across yields and deferred starts;
`Effect.tryPromise` runs its error mapper in the restored context. Scope closure enters its
uninterruptible region before running finalizers, and immediate child fibers register with
the parent before execution. Repetition preserves mixed failure/interruption causes.
Existing projection, shutdown, cancellation, and runtime tests protect these boundaries.
`Schema.isInt` changes JSON Schema output only; this application uses its runtime decoder.
The cache and transaction fixes affect APIs outside the production inventory.

The upgrade from `4.0.0-rc.113` to stable `4.0.0` preserves the APIs in the production inventory.
The source comparison covers `Effect`, `Cause`, `Exit`, `Fiber`, `Deferred`, `Semaphore`, and `Schema`.
The renamed Schema filters and changed `Effect.partition` result order are not used here.
`Effect.try` and `Effect.tryPromise` distinguish the direct callback overload from explicit
`{ try, catch }` error mapping. Existing callers already use the latter where typed errors are needed.
`Effect.acquireUseRelease` also runs the release action when the use callback throws synchronously.

| API | v3 to v4 boundary | Required repository behavior | Evidence |
| --- | --- | --- | --- |
| `Effect.tryPromise` | The `try` callback receives a runtime `AbortSignal`. | Raw fetch adapters combine it with timeout and business cancellation signals. pi-ai generation forwards it to the provider call. Rejecting promises use the typed error channel. | Adapter and AI provider interruption tests cover fetch cancellation. |
| `Effect.callback` | Replaces the retired `Effect.async` name and may return a cleanup Effect. | Worker listeners and termination are cleaned once; runtime interruption uses the supplied signal. | The callback semantic test covers interruption and completion; article import covers worker termination. |
| `Effect.forkChild` | Replaces `Effect.fork`; child startup is deferred unless `startImmediately: true` is set. | Image fetch children start immediately so turn order follows image order. Article images occupy at most 40 pending slots while a semaphore limits active fetches to four. | Runtime and bounded-concurrency tests cover deferred and immediate startup. |
| `Semaphore.make` | Replaces `Effect.makeSemaphore`. | Permits bracket image requests and are released after failure or interruption. | Image tests cover a failed batch reaching the final queued request. |
| `Deferred.make`, `Deferred.await`, `Deferred.succeed`, `Deferred.complete` | Deferred is no longer an Effect subtype. | Every wait and completion is explicit; commit turns always complete in an `ensuring` finalizer. | Image ordering, deduplication, and failure tests cover the coordination path. |
| `Fiber.join` | Fiber is no longer an Effect subtype. | Production code explicitly joins child image fibers before committing data. | Fiber startup and image concurrency tests cover this path. |
| `Effect.runPromise`, `Effect.runPromiseExit` | `runPromise` rejects with a squashed Cause; structured inspection requires an Exit. | Public Promise APIs use `runPromise`; package-internal workflows compose Effect operations directly. Semantic tests use `runPromiseExit` and v4 Cause guards. | AI composition tests assert the original tagged failure instead of a `FiberFailureImpl`. |
| `Cause.hasFails`, `Cause.hasDies`, `Cause.hasInterrupts`, `Exit.isFailure` | Cause is flattened; v3 Sequential and Parallel tree matching is retired. | Tests classify reasons through v4 guards only. | The runtime semantic suite covers all three reason classes. |
| `Effect.acquireUseRelease`, `Effect.ensuring` | Release remains guaranteed across success, failure, and interruption. | Timeout controllers, timers, response work, commit turns, and workers have one finalization path. | Adapter and callback cleanup tests cover release behavior. |
| `Effect.fn` | Named operations add stable stack and trace boundaries. | Public and non-trivial AI workflows use domain-first operation names without introducing service layers. | AI runtime tests execute the named operations through their Effect-native exports. |
| `Effect.promise` | Rejection remains a defect rather than a typed failure. | It is limited to promises whose implementations absorb rejection; other Promise boundaries use `tryPromise`. | Article response cancellation absorbs errors. |
| `Schema.decodeUnknownEffect` | Decoding reports `SchemaError` through the typed error channel. | HTTP JSON remains `unknown` until endpoint schemas validate consumed fields; schema failures map to domain response errors before business mapping or writes. | Provider model and models.dev tests cover malformed valid JSON and distinguish failures from defects. |
| `Scope.close`, `Effect.forkIn`, `Schedule.spaced` | Closing a scope interrupts and joins its children; spaced repetition waits after completion. | Recurring tasks never overlap themselves, acquire short database leases only for SQLite reads/writes, and receive an `AbortSignal` so shutdown interrupts in-flight network work promptly. | Main-process disposal, restore, and semantic-index tests cover timing and interruption with Vitest timer fixtures. |
| `Queue.make`, `Queue.take`, `Effect.timeoutOption` | A sliding capacity-one queue retains the latest pending request; timeout interrupts the waiting take. | Projection requests wake idle work and coalesce during a batch without replacing persisted job state. | Projection worker tests cover preemption, coalescing, database replacement, and disposal. |
| `Deferred.makeUnsafe`, `Deferred.doneUnsafe`, `Effect.timeoutOrElse`, `Effect.onExit`, `Fiber.await` | Callback boundaries can complete a Deferred directly; exit finalizers finish before a fiber's Exit is observable. | Embedding failures, timeouts, and disposal recycle the child process once and await OS exit before advancing the priority queue; aborting a request cancels only that caller without restarting a healthy worker. | Embedding service tests cover priority scheduling, queued/in-flight cancellation, timeout/failure recovery, and disposal. |
| `Effect.all`, `Effect.gen`, `Effect.try`, `Effect.catch`, `Effect.fail`, `Effect.succeed`, `Effect.sync`, `Effect.map`, `Effect.flatMap`, `Effect.mapError` | `Effect.catch` replaces `Effect.catchAll`; the remaining primitives have no repository-relevant v4 semantic change. | Keep explicit concurrency, composition, and typed error mapping at the call site. | Existing domain tests cover their behavior. |

## Upgrade procedure

1. Update `effect` and `@effect/vitest` in the `pnpm-workspace.yaml` catalog to the same exact v4
   stable, beta, or rc version; ranges and dist-tags are not allowed. `apps/desktop`, `packages/ai`,
   and `packages/core` reference them through `catalog:`.
2. Run `pnpm install --lockfile-only` and confirm `pnpm why effect -r` reports one version.
3. Diff the pinned package source for every API in the production inventory and update the
   semantic rows in this document before changing application code.
4. Run focused runtime tests and `mise run check`.
