# Renderer state boundary

业务代码（desktop renderer、`packages/reader-ui`、`apps/web`）禁止直接调用 `useState`、`useEffect`、`useLayoutEffect`、`useInsertionEffect`、`useEffectEvent`（由根 `.oxlintrc.json` 强制检查；测试文件与 5 个允许列表原语豁免）。React 使用默认导入。

## State Ownership

| State | Owner |
| --- | --- |
| 单组件/单 hook 局部 UI 状态 | `useReducer` |
| 跨组件共享且本地修改的状态（desktop store、articles、session、theme、app lock、assistant runs、reader session） | zustand（factory + React context 提供，保证测试与多阅读器隔离） |
| 由 UI 参数驱动的只读 IPC 查询（分页、搜索等） | TanStack Query |
| 可由 props/状态推导的值 | render 期间直接计算 |

每份数据只有一个 owner，不把 zustand 复制进 query，也不把 query 结果复制进 zustand。

## Rules

- 相关局部状态合进一个 reducer，action 按事件命名（如 `queryChanged`），不要封装通用 `useState` 替代品；联动状态在触发变更的 action/transition 里同步更新，不进 effect。
- 在 ref callback、事件处理、定时器和订阅中通过 `useStableCallback` 读取最新 props，不在 render 期间调用它或写 `ref.current`。
- 传给 `use()` 的 Promise 必须在 render 外创建一次（preload bridge 每次调用返回新 Promise）；ref callback 的更新会同步渲染，若在其中 suspend 会把视图替换成 fallback。
- DOM 监听、observer、焦点和测量用带 cleanup 返回值的 ref callback；需要跟随数据重绑时通过改变元素 `key` 触发。
- main 发来的菜单/命令直接调用 store action，不存进 state 等 effect 消费。

## React Windows & Query Client

- 每个窗口在 React 渲染前的启动模块加载初始数据并订阅 main 推送，订阅直接更新 zustand action 或 query cache，组件只读；开发模式用 `import.meta.hot.dispose` 释放订阅。
- 各窗口独立持有 store 与 query client，跨窗口一致性只通过 main 广播（如 `article:patched`），不在窗口间直接同步 store。
- 主窗口 query client 默认 `networkMode: 'always'`、`refetchOnWindowFocus: false`、`retry: false`（IPC 不依赖 `navigator.onLine`，切窗不重复读 IPC）；应用锁定时同步清空 query cache 与 store。

## MyGo Native UI

- `internal/native` 持有书库、筛选条件、设置与当前阅读器。`internal/reader` 持有选区、排版、阅读位置和讨论窗口状态。界面使用 MyGo signal，写入以宿主返回的数据为准。
- 临时打开 React 阅读器时保留原生书库状态。返回时从宿主重新加载数据，释放 WebView。阅读进度、已保存的批注、想法和对话共用 SQLite。字号、栏宽、纸张、沉淀线颜色和 PDF 护眼模式通过用户目录里的 `reader-preferences.json` 在两个界面间同步。

## Allowed Effect Primitives

仅以下 5 个原语可使用 React effect（已在 `.oxlintrc.json` 白名单登记）：`useEventListener`、`useInterval`、`useDesktopEvent`、`useMountEffect`（无依赖，不响应数据变化）、`useStableCallback`。读取窗口尺寸用 `useSyncExternalStore`（`useWindowSize`）。
