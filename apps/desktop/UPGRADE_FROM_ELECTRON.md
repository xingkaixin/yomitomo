# Electron 到 MyGo 升级指南

## 1. 数据与凭据

MyGo 安装包沿用 Electron 的应用标识和数据目录。

| 项目 | 兼容路径 / 规格 |
| --- | --- |
| Bundle ID / App ID | `app.yomitomo.desktop` |
| `userData` 目录 | macOS: `~/Library/Application Support/@yomitomo/desktop`<br>Windows: `%APPDATA%\@yomitomo\desktop`<br>（环境变量 `YOMITOMO_USER_DATA_DIR` 同样生效） |
| SQLite 数据库 | `<userData>/yomitomo.sqlite`（`__yomitomo_metadata.database_reader_level <= 4`，WAL + 外键） |
| 本地媒体与模型 | `ebooks/*.{epub,azw3,mobi}`、`pdf/*.pdf`、`assets/pdf-thumbs/*.jpg`、`models/reading-memory-embedding-v1/` |
| Keychain / Credential Manager | macOS 复用 `app.yomitomo.desktop` 服务；Windows 自动回退读取旧 `@napi-rs/keyring` 的 `<account>.<service>` 目标名并前向迁移 |
| 应用锁 PIN | 使用与 Node `crypto.scrypt(pin, salt, 32)`（N=16384, r=8, p=1）完全一致的校验与存储格式 |
| ChatGPT OAuth | 直接复用 `chatgpt_oauth_accounts` 表与 `chatgpt-oauth:default:<uuid>:credentials` 钥匙串记录 |

首次解锁并读取书库时，MyGo 从 Chromium 的本地存储导入阅读偏好、分主题背景、PDF 护眼模式和未提交的沉淀草稿。已有的 WebView 设置会保留。完整备份继续使用 Electron 的目录格式，恢复时请选择含清单的目录。

在 `apps/desktop` 下运行 `YOMITOMO_ELECTRON_TEST_DIR=/path/to/test-library go test -count=1 -run '^TestReadElectronLibrary$' ./internal/store`，可用 Electron 创建的测试书库检查兼容性。目录应包含 `yomitomo.sqlite`。测试只读临时副本，未设置目录时跳过。

应用内微信读书改用系统 WKWebView 或 WebView2，首次打开时需要重新扫码。已同步的书籍、划线和想法仍保存在 SQLite 中。

## 2. 过渡版本

以下命令在 `apps/desktop` 中运行，以 `0.20.0` 为例。应用版本、过渡清单和发布标签要对应同一版本。旧用户需要 Electron 能识别的升级包。过渡版本本身也要带上 MyGo 的更新源和公钥，才能接收下次更新。

构建时通过环境注入 `MYGO_UPDATER_PUBLIC_KEY` 和配对的 `MYGO_UPDATER_PRIVATE_KEY`。前者是 MyGo 的公开验签密钥，后者只供打包工具签发更新。未配置公钥的本地构建会显示不支持更新。仅配置公钥可以检查更新，但不会生成签名归档。

### macOS

1. 编译本地向量库，在已配置 Developer ID 签名和公证的发布环境构建应用。

   ```bash
   cargo build --release --manifest-path native/yomitomo-embed/Cargo.toml
   pnpm run make:mac-arm -version 0.20.0
   ```

2. 确认应用签名与公证有效。将 Sparkle 2.10.1 的 `generate_appcast` 放在 PATH 中，或用 `--generate-appcast` 指定可执行文件。用旧 Electron 公钥对应的 `SPARKLE_ED_PRIVATE_KEY` 环境变量签发过渡包。

   ```bash
   node packaging/scripts/generate-transition-manifests.mjs --version 0.20.0 --mac-app build/darwin-arm64/Yomitomo.app --out build/transition
   ```

3. 发布 `Yomitomo-0.20.0-mac-arm64.zip` 和 `appcast-mac-arm64.xml`。保留 `mygo.config.ts` 中的 `SUPublicEDKey`，否则 Sparkle 会跳过 ZIP 签名。

### Windows

1. 在 Windows x64 编译本地向量库，生成 NSIS 安装程序。

   ```bash
   cargo build --release --manifest-path native/yomitomo-embed/Cargo.toml
   pnpm run make:win-x64 -version 0.20.0
   ```

2. 完成安装包签名后生成 Electron 清单。生成后不要再修改安装包。

   ```bash
   node packaging/scripts/generate-transition-manifests.mjs --version 0.20.0 --win-exe build/windows-amd64/yomitomo-setup-0.20.0-amd64.exe --out build/transition
   ```

3. 发布 `Yomitomo-0.20.0-win-x64.exe` 和 `latest.yml`。安装程序识别 electron-updater 的 `--updated` 和 `--force-run` 参数。用户选择重启时自动打开新版，正常退出时保持关闭。

## 3. MyGo 自更新

发布前先部署支持新文件名的下载 Worker。每个平台的发布资产同时包含以下文件，由 R2 同步工作流写入对应路径。更新源为 `https://download.yomitomo.app/updates`。

- `update-darwin-arm64.json` 和 `update-windows-amd64.json` 由最新正式版提供。
- `yomitomo-<version>-<target>.tar.gz` 和可选的 `yomitomo-<from>-to-<version>-<target>.delta` 放在目标版本下。

客户端启动 8 秒后检查一次，之后每 24 小时检查。自动检查只提示有新版本，手动检查命中时打开更新窗口。用户选择下载后由 MyGo 验签，重启或下次启动时切换版本。

现有 `.github/workflows/release.yml` 仍使用 Electron 打包命令。首个 MyGo 发布标签需要单独接入正式签名、公证和上述资产上传步骤。
