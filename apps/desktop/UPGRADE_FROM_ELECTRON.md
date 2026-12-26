# Electron 到 MyGo 无缝升级指南

本文档记录将现有 Electron 版 Yomitomo 用户无缝过渡到 MyGo 版（`apps/desktop`）的兼容约束与发布步骤。

## 1. 数据与凭据自动兼容（用户零操作）

MyGo 宿主在打包态（`mygo.App.IsPackaged() == true`）下与 Electron 保持完全一致的身份与存储路径：

| 项目 | 兼容路径 / 规格 |
| --- | --- |
| Bundle ID / App ID | `app.yomitomo.desktop` |
| `userData` 目录 | macOS: `~/Library/Application Support/@yomitomo/desktop`<br>Windows: `%APPDATA%\@yomitomo\desktop`<br>（环境变量 `YOMITOMO_USER_DATA_DIR` 同样生效） |
| SQLite 数据库 | `<userData>/yomitomo.sqlite`（`__yomitomo_metadata.database_reader_level <= 4`，WAL + 外键） |
| 本地媒体与模型 | `ebooks/*.{epub,azw3,mobi}`、`pdf/*.pdf`、`assets/pdf-thumbs/*.jpg`、`models/reading-memory-embedding-v1/` |
| Keychain / Credential Manager | macOS 复用 `app.yomitomo.desktop` 服务；Windows 自动回退读取旧 `@napi-rs/keyring` 的 `<account>.<service>` 目标名并前向迁移 |
| 应用锁 PIN | 使用与 Node `crypto.scrypt(pin, salt, 32)`（N=16384, r=8, p=1）完全一致的校验与存储格式 |
| ChatGPT OAuth | 直接复用 `chatgpt_oauth_accounts` 表与 `chatgpt-oauth:default:<uuid>:credentials` 钥匙串记录 |

> 注意：微信读书网页登录态位于浏览器 Cookie 分区（Chromium → 系统 WKWebView / WebView2），升级后如使用“应用内微信读书”需要扫码重新登录一次（原有已同步的书籍、划线与想法在 SQLite 中完整保留）。

## 2. 过渡版本发布流程

建议在过渡版本（如 `v0.20.0`）同时发布 **Electron 识别的升级入口** 和 **MyGo 后续自更新清单**：

### macOS（Sparkle 2.10.1 原位替换）
1. 准备资源与原生模块：
   ```bash
   cd apps/desktop/native/yomitomo-embed && cargo build --release
   cd ../.. && node scripts/prepare-resources.mjs
   ```
2. 构建并签名/公证 `Yomitomo.app`（`CFBundleIdentifier = app.yomitomo.desktop`）：
   ```bash
   cd apps/desktop && go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.16 build -platform darwin/arm64
   ```
3. 生成 Sparkle 过渡包与 `appcast-mac-arm64.xml`（使用现有 `SPARKLE_ED_PRIVATE_KEY`）：
   ```bash
   node packaging/scripts/generate-transition-manifests.mjs --version 0.20.0 --mac-app build/Yomitomo.app --out build/transition
   ```
4. 将 `Yomitomo-0.20.0-mac-arm64.zip` 与签名后的 `appcast-mac-arm64.xml` 发布到现有 Release / R2 通道。旧 Electron 用户点击检查更新后，Sparkle 会校验 EdDSA 签名并原位替换 `/Applications/Yomitomo.app`。

### Windows（NSIS 原位覆盖）
1. 在 Windows x64 构建 `yomitomo_embed.dll` 并执行 `node scripts/prepare-resources.mjs`。
2. 构建 NSIS 安装包（`mygo.json` 已挂载 `packaging/windows/electron-migration.nsh`，自动结束旧进程、清理 Electron 残留文件并删除旧卸载注册表项 `3b03f8cf-76be-5678-bcef-2b67d2eb70b1`）：
   ```bash
   cd apps/desktop && go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.16 build -platform windows/amd64
   ```
3. 生成 `electron-updater` 兼容的 `latest.yml`：
   ```bash
   node packaging/scripts/generate-transition-manifests.mjs --version 0.20.0 --win-exe build/yomitomo-setup-0.20.0-amd64.exe --out build/transition
   ```
4. 将 `Yomitomo-0.20.0-win-x64.exe` 和 `latest.yml` 发布到现有通道；旧 Electron 用户自动静默升级为 MyGo 版本。

## 3. 升级后的后续版本（MyGo 原生自更新）

过渡版本装机后，应用内置 `mygo.Updater`（支持 Ed25519 签名、bsdiff 增量补丁与启动崩溃自动回滚）。如需走 `download.yomitomo.app` 代理，仅需在 `apps/download/src/index.ts` 与 `.github/workflows/sync-release-to-r2.yml` 放行 MyGo 清单文件名：
- `update-darwin-arm64.json` / `update-windows-amd64.json`
- `yomitomo-<version>-darwin-arm64.tar.gz` / `yomitomo-<version>-windows-amd64.tar.gz`
- `yomitomo-<from>-to-<version>-<target>.delta`
