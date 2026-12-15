<p align="center">
  <img src=".github/assets/app-icon.png" width="80" height="80" alt="">
</p>

<h1 align="center">HW Music</h1>

<p align="center">
  基于 Go、MyGo、WebView2 和 Vue 3 构建的非官方华为音乐 Windows 桌面客户端。
</p>

<p align="center">
  <a href="https://github.com/Github-newbee/hw-music/releases/latest"><strong>下载 Windows x64 版</strong></a> ·
  <a href="#扫码登录">扫码登录</a> ·
  <a href="#开发与构建">开发与构建</a> ·
  <a href="CHANGELOG.md">更新记录</a>
</p>

## 软件预览

![HW Music 播放界面：左侧是曲库导航，中间展示专辑封面，右侧同步高亮歌词](public/preview.png)

## 快速开始

下载 `hw-music-setup-版本号-amd64.exe`，用同版 `SHA256SUMS` 核对安装包后运行。需要 [WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/)。如果之前使用独立版 exe，请先退出旧版，再安装新版。

**不登录也能用。** 打开后可以播放内置曲目、搜索华为音乐，或在「本地曲库」批量导入音频。在线歌曲能否完整播放取决于平台提供的资源和帐号权益。

- **收藏**：登录后，在线歌曲的收藏与取消收藏会同步到华为帐号。手机上改动后，重新打开「我喜欢的音乐」或点击「刷新云端收藏」。游客收藏不会自动上传，退出后仍可查看。本地歌曲始终只在本机收藏。
- **歌词**：点击带时间的歌词可跳转播放。点击播放栏的「词」打开双行桌面歌词，可调整字号、颜色或锁定窗口。锁定后鼠标点击可穿透，移入面板即可解锁。
- **缓存**：再次播放时优先使用本机缓存。游客与各帐号分开缓存，最多保留 7 天，共用 512 MiB。试听缓存仍是试听。

## 扫码登录

安装包不含登录配置。在[华为开发者后台](https://developer.huawei.com/consumer/cn/doc/hmscore-guides/open-platform-oauth-0000001053629189/)启用华为帐号 PKCE 登录，登记 [HTTPS 回调地址](https://developer.huawei.com/consumer/cn/doc/HMSCore-Guides-V5/set-redirect-uri-0000001055126949-V5/)，然后在 `HW Music.exe` 旁创建 UTF-8 编码的 `.env`：

```dotenv
HW_MUSIC_CLIENT_ID=你的应用ClientID
HW_MUSIC_REDIRECT_URI=https://your-app.example/oauth/callback
```

重启后点击右上角「扫码登录」，用手机确认。登录会话保存在当前用户的 Windows 凭据管理器中，退出帐号时清除。

也可以设置同名 Windows 用户环境变量，优先于 `.env`。升级或迁移前请备份 `.env`，不要提交或随安装包分发。

<details>
<summary>本机调试：复测听澜的扫码流程</summary>

以下公开参数仅供本机复测。该 Client ID 并非为 HW Music 注册，不代表获得了分发授权。

```dotenv
HW_MUSIC_CLIENT_ID=101444301
HW_MUSIC_REDIRECT_URI=hms://redirect_uri
```

</details>

<details>
<summary>登录、播放或收藏同步失败怎么办？</summary>

- 临时断网后点击「重试验证」。播放或同步收藏时若确认登录失效，客户端会退出该帐号，请重新扫码。退出时会从播放队列移除在线歌曲，正在播放的本地歌曲不受影响。
- 收藏变更经云端确认后才更新爱心。同步失败时保留原状态，刷新云端收藏后再试。
- 按 `Win + R`，打开 `%LOCALAPPDATA%\HW Music\logs`，按出错时间查看 `playback.log`。`song` 标识同一首歌，`attempt` 区分播放尝试。日志仅保存在本机，不含歌名、帐号、令牌或播放链接。

</details>

## 开发与构建

桌面端使用 Go、MyGo 和 WebView2，界面使用 Vue 3 和 TypeScript。准备 Windows x64、Node.js 24、[pnpm](frontend/package.json) 和 [Go](backend/go.mod)。

双击 `dev.cmd` 启动支持热更新的桌面窗口，登录配置放在 `build/.env`。仅调试界面可用 `pnpm --dir frontend run dev`，浏览器预览不支持登录。

在仓库根目录运行以下 PowerShell 命令，生成的程序和安装包位于 `build/windows-amd64/`。构建前请退出该目录中运行的旧版，并备份目录内的 `.env`。

```powershell
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend run build
$env:GOTOOLCHAIN = 'auto'
go -C backend tool mygo build -platform windows/amd64
```

<details>
<summary>维护者：签名与发布</summary>

首次发布前在仓库外生成一次更新密钥：

```powershell
$keyDir = Join-Path $env:LOCALAPPDATA 'HW Music Release Keys'
go -C backend tool mygo keygen -o "$keyDir"
```

在 GitHub Actions 中，将 `mygo-update.pub` 存为仓库变量 `MYGO_UPDATER_PUBLIC_KEY`，将 `mygo-update.key` 存为机密 `MYGO_UPDATER_PRIVATE_KEY`。离线备份私钥，不要提交或重复生成；已安装的客户端依赖原公钥验证更新。

1. 更新 `frontend/package.json` 的 `version`，在 [CHANGELOG.md](CHANGELOG.md) 添加对应的 `## 版本号` 章节。
2. 推送提交，等待 **Windows CI and Release** 通过。为该提交创建并推送 `v主.次.补丁` 格式的标签，不要移动已发布的标签。
3. 核对 Releases 草稿中的说明、安装包、`SHA256SUMS`、`update-windows-amd64.json` 和签名更新归档，再手动发布为最新正式版。草稿不会触发客户端更新。

本地构建默认不启用自动更新。详见 MyGo 的[构建与分发](https://mygo.run/zh/docs/distribution)和[自动更新](https://mygo.run/zh/docs/updates)。

</details>

## 设计与素材

界面设计致敬「汽水音乐」。HW Music 是独立项目，与华为、汽水音乐均无官方关联。

演示曲目《地出》《返航以后》的旋律和同步文字为本项目原创。封面取自 NASA 阿波罗 8 号的 [Earthrise（AS08-14-2383）](https://images.nasa.gov/details/as08-14-2383)，第二张经过裁切和调色。
