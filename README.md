<p align="center">
  <img src=".github/assets/app-icon.png" width="96" height="96" alt="HW Music 应用图标">
</p>

<h1 align="center">HW Music</h1>

<p align="center">
  一款面向 Windows 的非官方华为音乐桌面播放器。<br>
  既能搜索华为音乐曲库，也能播放本地歌曲，支持音频缓存和同步桌面歌词。
</p>

## 项目介绍

HW Music 用 Go 和 MyGo 管理桌面窗口与音乐会话，用 Vue 3 和 TypeScript 构建在 WebView2 中运行的播放器界面。内置两首原创演示曲目，不登录也能体验播放、切歌和歌词同步。

**设计致敬「汽水音乐」。** 播放页的布局、随封面变化的背景色，以及歌词与播放控件的排布，都以汽水音乐为参照。HW Music 是独立项目，并非汽水音乐或华为音乐的官方客户端。

项目分为 `frontend/`（Vue 界面）和 `backend/`（Go 桌面宿主）。

## 运行

Windows x64 用户可在本仓库的 **Releases** 页面下载 `hw-music-setup-版本号-amd64.exe` 和同版 `SHA256SUMS`。在 PowerShell 中运行 `Get-FileHash .\hw-music-setup-0.1.0-amd64.exe`（文件名换成下载的版本），将结果与 `SHA256SUMS` 中该安装程序的 SHA-256 对照；一致后再双击安装。运行需要 Microsoft Edge WebView2 Runtime。

旧版独立 exe 不会自动迁移，请先退出旧版，再运行新版安装程序。通过正式渠道安装的新版支持经签名校验的应用内更新，也可以手动下载新版安装程序。未配置扫码登录时仍可搜索歌曲。

在「本地曲库」中可以一次选择多个音频文件。导入的音乐保存在当前设备，重新打开客户端后仍可播放，无需登录。点歌曲旁的爱心即可在「我喜欢的音乐」中找到它。

在线播放时会在后台缓存音频。缓存完成后，再次选中同一首歌会优先从本机播放，不再请求播放地址；歌词和封面仍可能需要联网。游客和各账号的缓存分开，试听仍是试听。缓存保留最多 7 天，共用 512 MiB；未缓存或已过期时照常在线播放。

扫码登录成功或启动时恢复登录后，帐号收藏会自动合并到「我喜欢的音乐」。已有收藏保留，同一首在线歌曲不会重复出现。在本机点爱心不会改动华为帐号收藏。

切歌时，侧栏、播放栏和主区背景随当前封面变色；无法从封面取色时，按曲目配色。

点击播放栏音量左侧的播放模式按钮，可在列表循环与随机播放之间切换。点击「词」打开置顶的双行桌面歌词。歌词窗口可拖动，可切歌、播放或暂停；在设置中可调整字号和高亮颜色。点击歌词面板右上角的锁可锁定歌词。锁定后，鼠标移出面板时只显示歌词，点击歌词可穿透到下方窗口。鼠标移入面板时，右上角会显示闭锁图标，点击即可恢复面板和工具栏。

主窗口的最小化、最大化/还原和关闭按钮位于搜索栏右侧。拖动顶栏空白处可移动窗口，双击可最大化或还原。

## 扫码登录

在实际运行的 `HW Music.exe` 同目录创建 UTF-8 的 `.env` 文件（本地发布构建为 `build/windows-amd64/.env`，`dev.cmd` 仍用 `build/.env`）。从旧版迁移时，请把原 exe 旁的 `.env` 复制到新位置，或将以下两项设为 Windows 用户环境变量，以免重新安装时需要复制配置。每行填写一个 `名称=值`，保存后重新启动。已设置的同名进程环境变量优先于文件；不要把 `.env` 随安装包分发。

使用自己的应用时，在华为开发者后台启用华为帐号 PKCE 登录并登记 HTTPS 回调地址，然后填入公开 Client ID 和回调地址：

```dotenv
HW_MUSIC_CLIENT_ID=替换为自己的应用 Client ID
HW_MUSIC_REDIRECT_URI=https://your-app.example/oauth/callback
```

仅在本机复测听澜验证过的扫码链路时，可以使用同一组公开 OAuth 参数。该 Client ID 并非为 HW Music 注册；能登录不代表有权用它分发客户端。

```dotenv
HW_MUSIC_CLIENT_ID=101444301
HW_MUSIC_REDIRECT_URI=hms://redirect_uri
```

点击右上角「扫码登录」，在华为授权页用自己的手机扫码确认。应用在隔离窗口内拦截回调，不注册系统 `hms://` 协议。Go 校验回调地址和随机 state，用 PKCE 兑换帐号令牌，再申请并用一次只读收藏请求验证音乐会话。验证通过后才显示「华为音乐已登录」。Windows 版会把已验证的音乐会话存入当前 Windows 用户的凭据管理器。下次启动时自动验证，验证成功后恢复登录；会话失效时提示重新扫码。临时断网会保留凭据，联网后点「重试验证」即可。点「退出账号」会同时清除保存的凭据。旧版本的进程内会话需要在新版扫码一次才能保存。

参考[华为帐号 OAuth 2.0 接入说明](https://developer.huawei.com/consumer/cn/doc/hmscore-guides/open-platform-oauth-0000001053629189/)以及[回调地址配置说明](https://developer.huawei.com/consumer/cn/doc/HMSCore-Guides-V5/set-redirect-uri-0000001055126949-V5/)。

在线播放时，客户端从播放响应中读取歌词。带时间的歌词会随播放高亮，可以点击跳转；纯文本歌词按行展示。平台未返回歌词时显示「暂无歌词」。

## 桌面热更新调试

在 Windows 双击仓库根目录的 `dev.cmd`，或在根目录的 PowerShell 运行 `.\dev.cmd`。脚本会启动 Vite 并打开桌面窗口。修改并保存 `frontend/src/` 下的 Vue、TypeScript 或样式文件，窗口会自动更新。关闭这个桌面窗口会同时停止本次启动的 Vite。

首次启动时，脚本会按需安装前端依赖并构建缺少的前端资源。每次启动都会构建 `build/hw-music-dev.exe`，可在窗口中右键选择 `Inspect` 打开开发者工具。发布版 `build/windows-amd64/HW Music.exe` 关闭开发者工具，主界面、桌面歌词和授权页均不显示浏览器默认右键菜单。热更新桌面窗口支持扫码登录和在线搜索；登录配置仍从 `build/.env` 读取，修改配置后需重启脚本。直接用浏览器打开 Vite 地址只能调试界面，不能登录。

## 从源码构建

在 Windows x64 上准备 Node.js 24、pnpm（版本见 `frontend/package.json` 的 `packageManager`）、Go（版本见 `backend/go.mod`）和 WebView2 Runtime。在仓库根目录运行：

```powershell
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend run build
$env:GOTOOLCHAIN = 'auto'
go -C backend tool mygo build -platform windows/amd64
& '.\build\windows-amd64\HW Music.exe'
```

`backend/mygo.config.ts` 配置应用名称、图标、输出目录和更新源；MyGo CLI 由 `backend/go.mod` 固定。先构建前端，再运行 MyGo，以便 Go 嵌入最新界面。应用和安装程序位于 `build/windows-amd64/`。本地默认不启用更新；配置密钥的发布构建还会生成签名更新归档、平台清单和 `build/SHA256SUMS`。详见 MyGo 的[构建与分发](https://mygo.run/zh/docs/distribution)和[自动更新](https://mygo.run/zh/docs/updates)。

单独调试界面时运行 `pnpm --dir frontend run dev`。桌面版将构建后的界面和演示音频嵌入可执行文件。前端用 `pnpm --dir frontend run lint` 检查代码规则，用 `pnpm --dir frontend run format:check` 检查格式。完整提交前检查见 [AGENTS.md](AGENTS.md)。

## 发布新版本（维护者）

`frontend/package.json` 的 `version` 是版本号来源。正式版本采用 `主.次.补丁`：不兼容变更升主版本，新增功能升次版本，兼容修复升补丁版本；Git 标签在版本号前加 `v`。不要移动已经发布的标签。

首次配置更新签名时，在仓库根目录运行以下 PowerShell 命令。输出目录必须位于仓库之外，只为本项目生成一次密钥：

```powershell
$keyDir = Join-Path $env:LOCALAPPDATA 'HW Music Release Keys'
go -C backend tool mygo keygen -o "$keyDir"
```

在仓库 **Settings → Secrets and variables → Actions** 中，将 `mygo-update.pub` 的内容保存为仓库变量 `MYGO_UPDATER_PUBLIC_KEY`，将 `mygo-update.key` 的内容保存为仓库机密 `MYGO_UPDATER_PRIVATE_KEY`。离线安全备份私钥；不要提交、打印、上传为附件或每次发布重新生成。已安装的客户端依赖原公钥验证后续更新。

1. 更新 `version`（首次发布沿用 `0.1.0`），并在根目录 [CHANGELOG.md](CHANGELOG.md) 的 `## 版本号` 下写明本次变化。这一节用于草稿正文和客户端更新说明。
2. 提交代码、版本号和更新说明，推送到 GitHub，等 **Windows CI and Release** 检查通过。
3. 在要发布的提交上创建对应标签（以首版为例）：

   ```sh
   git tag -a v0.1.0 -m "HW Music v0.1.0"
   git push origin v0.1.0
   ```

   普通分支推送和 PR 只检查并构建，不使用发布密钥。标签通过版本、更新说明和代码检查后，发布任务才使用 `contents: write` 和签名密钥运行 MyGo `build -upload`。缺少任一密钥配置则不上传；重试允许更新草稿，但不会覆盖已公开版本。无需个人访问令牌。

4. 等工作流成功，在 **Releases** 打开同名草稿，核对正文、Windows x64 安装程序、`SHA256SUMS`、`update-windows-amd64.json` 和签名更新归档；如有增量更新也一并保留。确认后再手动发布为最新正式版。草稿不会向客户端提供更新；更新包签名不等同于 Windows 代码签名。

## 演示素材

《地出》和《返航以后》的器乐旋律及同步展示文字为本项目创作。两张封面均取自 NASA 阿波罗 8 号任务的 [Earthrise（AS08-14-2383）](https://images.nasa.gov/details/as08-14-2383)；《返航以后》的暖色余晖版本由同一张照片裁切、调色而成。

Windows 应用图标使用「珊瑚金渐变音符图标」，侧栏 HW Music 名称旁使用透明的「渐变彩色音乐符号」。
