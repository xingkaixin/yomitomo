# Desktop renderer style ownership

目标：新增或修改样式直接落在拥有语义的模块内，不靠后置覆盖层修补。

## 入口与模块归属

- `apps/desktop/src/renderer/src/styles.css` 是唯一全局 CSS 入口，只管 import 顺序，不写具体组件规则：基础层 → 各功能域样式（`shell`、`settings`、`library`、`annotation-discussion`、`distillation-library`、`source-*`）→ **末尾固定为 `styles/popup-motion.css`**（依赖后置层叠控制全局 popup/dialog 动效与开合状态）。
- 区域专属样式与响应式 `@media` 放在所属域模块内，不建跨模块响应式集合文件。
- Tailwind 仅用于单组件一次性布局与间距；可复用状态/variant、交互组合、动效/弹层以及依赖 `AppTheme` 变量的表面/文字/边框/阴影进对应 CSS partial。

## MyGo 原生界面

- `apps/desktop/src/mygo/native-reader-resources.ts` 从桌面主题、图标和本地化资源提取原生界面所需数据。Vite 在构建时生成 `native-reader.json`，同时打包字体、图片和音效。
- `internal/reader/resources.go` 解析这份资源。原生桌面和阅读器共用主题，布局归各自的 MyGo 控件。

## 颜色与 Reader UI 边界

- UI 颜色只来自 `AppTheme`（`--app-*`）和 `ReaderTheme`（`--app-reader-*`）变量，亮暗主题输出同一组 token；半透明色用预设透明度变量 `--<name>-a<百分比>`，固定混色在主题生成阶段用 `mixColors` 计算。
- `color-mix` 仅用于运行时动态色（助手色、书封色、@提及色、批注色、`currentColor`）；`reader-bilingual-translation-styles.ts` 会注入 EPUB iframe（只有 `--reader-*` 变量），保留 `color-mix` 且**不得引用 `--app-*`**。
- 不随主题变化的物体色（书封材质、统计印章、图片遮罩）留在所属模块。
- `packages/reader-ui` 不得依赖 desktop renderer、Electron 或 desktop-only 主题；desktop 对嵌入式阅读器的桥接样式留在 source reader 模块内，并限定在 `.source-reader-shell` / `.source-ebook-reader-shell` / `.source-pdf-reader-shell` 作用域。
