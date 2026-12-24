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
- **缓存**：在线播放时直接缓存收到的音频，不为缓存额外下载整首歌。只有完整的音频才会保留，提前切歌或跳过部分内容时可能不会缓存。再次播放时优先使用本机缓存。游客与各帐号分开缓存，最多保留 7 天，共用 512 MiB。试听缓存仍是试听。

## 扫码登录

安装包不含登录配置。在[华为开发者后台](https://developer.huawei.com/consumer/cn/doc/hmscore-guides/open-platform-oauth-0000001053629189/)启用华为帐号 PKCE 登录，登记 [HTTPS 回调地址](https://developer.huawei.com/consumer/cn/doc/HMSCore-Guides-V5/set-redirect-uri-0000001055126949-V5/)，然后在 `HW Music.exe` 旁创建 UTF-8 编码的 `.env`：

```dotenv
HW_MUSIC_CLIENT_ID=你的应用ClientID
HW_MUSIC_REDIRECT_URI=https://your-app.example/oauth/callback
```

重启后点击右上角「扫码登录」，用手机确认。登录会话保存在当前用户的 Windows 凭据管理器中，退出帐号时清除。

也可以设置同名 Windows 用户环境变量，优先于 `.env`。升级或迁移前请备份 `.env`，不要提交或随安装包分发。

**默认免扫码恢复**：无需应用密钥。扫码登录后，客户端在本次运行期间按需恢复同一帐号。重启后仍可使用已保存的有效登录；如需重新启用免扫码恢复，点「重新扫码」并使用原帐号。

**标准续期（可选）**：[华为的刷新接口](https://developer.huawei.com/consumer/cn/doc/development/HMSCore-References/account-obtain-token_hms_reference-0000001050048618)要求匹配 Client ID 的 Client Secret。仅限自有应用的受信任本机调试：通过启动进程的环境变量 `HW_MUSIC_CLIENT_SECRET` 注入密钥，再扫码登录。配置密钥后使用标准续期，不同时启用免扫码恢复。客户端不从 `.env` 读取该密钥，不要把它写入脚本、发给他人或随安装包分发。

<details>
<summary>本机调试：复测听澜的扫码流程</summary>

以下公开参数仅供本机复测。该 Client ID 并非为 HW Music 注册，不代表获得了分发授权。

```dotenv
HW_MUSIC_CLIENT_ID=101444301
HW_MUSIC_REDIRECT_URI=hms://redirect_uri
```

</details>

<details>
<summary>免扫码恢复如何工作？</summary>

扫码后，客户端保留隔离的临时浏览器会话，退出帐号或关闭程序时释放。每 15 分钟只读检查一次音乐会话，连续两轮被拒且未恢复时暂停后台检查。

只有播放、收藏或后台检查与最近播放复核都返回 `990000` 时，才尝试免交互授权，最多等 25 秒接收回调。并发请求共用一次授权，原帐号验证通过后仅重试被拒的歌曲或收藏列表当前页一次，不自动重放收藏写入。

每轮结束后冷却 5 分钟。冷却结束不会主动授权，只有再次确认跨接口拒绝才会开始下一轮。连续两轮恢复失败、需要交互、授权被拒或帐号不一致时停止自动恢复，保留当前登录，请用原帐号重新扫码。

在 `playback.log` 中查看 `sso.request` 的触发来源、`sso.cooldown` 的剩余冷却时间和 `sso.result` 的授权结果。`outcome=verified` 表示已验证新音乐会话，`sso.tokens` 的 `oauthChanged` 和 `musicChanged` 仅表示两种令牌是否变化。`sso.replay` 的 `resolved=true` 表示重新取得播放地址，实际开始播放看同一 `attempt` 的 `media.playing`。

</details>

<details>
<summary>登录、播放或收藏同步失败怎么办？</summary>

- 如自动恢复未通过，点击「重新扫码」，用原帐号授权即可保留播放队列和进度。取消、扫码失败或使用其他帐号都不会替换原登录。
- 日志中 `api.denied` 的 `historyProbe` 标记是否为最近播放验证请求。`reason` 仅记录错误描述的分类，如 `auth`（认证相关）、`permission`（权限相关）、`rate_limit`（限流）、`empty`（无描述）或 `other`（无法归类），不保存原文。
- 配置标准续期后每 5 分钟只读检查一次。扫码获得刷新令牌时，客户端通常会在华为帐号访问令牌到期前 5 分钟续期。提前续期失败不会清除当前音乐会话。服务明确提示登录失效时仍会尝试续期，成功后重试一次被拒绝的播放或收藏请求。刷新令牌不写入磁盘，重启后需重新扫码才能恢复标准续期。
- `oauth.login` 中的 `refreshConfigured`、`refreshIssued` 分别表示已配置应用密钥、收到刷新令牌。`accessExpiresInSeconds` 为本次访问令牌有效秒数，`known: false` 表示未知。刷新返回 `invalid_response` 时，`response` 区分空响应、截断、格式或类型错误及响应过大，不记录原文。
- 启动时无法验证保存的登录，可点击「重试验证」，也可用原帐号「重新扫码」，无需先退出。若要更换帐号，先点击「退出账号」。退出时会从播放队列移除在线歌曲，正在播放的本地歌曲不受影响。
- 收藏变更经云端确认后才更新爱心。同步失败时保留原状态，刷新云端收藏后再试。
- 按 `Win + R`，打开 `%LOCALAPPDATA%\HW Music\logs`，按出错时间查看 `playback.log`。`appVersion`、`pid`、`instanceId` 分别标识版本、进程和本次启动；同一实例内 `song` 标识同一首歌，`attempt` 区分播放尝试。日志仅保存在本机，不含歌名、帐号、令牌或播放链接。
- `session.check` 中 `request` 为 `periodic` 表示后台检查。`session.expiry` 的 `remainingSeconds` 是扫码或续期时根据音乐服务返回值估算的剩余秒数；`known: false` 表示无法确定。
- 续期失败时，查看同一时段的 `session.refresh`。`refreshStage` 为 `oauth` 表示华为帐号令牌兑换失败，`oauth.refresh` 中的 `http`、`code` 和 `subCode` 分别为 HTTP 状态、错误类别或主错误码、子错误码。可查阅[华为错误码说明](https://developer.huawei.com/consumer/cn/doc/development/HMSCore-Guides/open-platform-error-0000001053869182)。`music_login` 表示音乐会话建立失败，`verify` 表示新会话验证失败。`accessExpiresInSeconds` 是华为帐号访问令牌的有效秒数，不代表音乐会话时长。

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
