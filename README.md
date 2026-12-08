# HW Music

面向 Windows 的华为音乐客户端界面原型，使用 MyGo、WebView2、Vue 3 和 TypeScript。演示曲库包含两首本地合成器小品，支持播放、切歌、定位、同步歌词、曲库搜索及本地收藏。顶部搜索框查询华为在线曲库。点击搜索结果可播放平台实际返回的标准音质资源，游客可试听部分曲目。

项目分为 `frontend/`（Vue 界面）和 `backend/`（Go 桌面宿主）。各层职责、API 契约和扩展方式见[桌面端架构](docs/architecture.md)。

## 运行

双击 `build\hw-music.exe`。未配置扫码登录时仍可搜索歌曲。

在「本地曲库」中可以一次选择多个音频文件。导入的音乐保存在当前设备，重新打开客户端后仍可播放，无需登录。点歌曲旁的爱心即可在「我喜欢的音乐」中找到它。

在线播放时会在后台缓存音频。缓存完成后，再次选中同一首歌会优先从本机播放，不再请求播放地址；歌词和封面仍可能需要联网。游客和各账号的缓存分开，试听仍是试听。缓存保留最多 7 天，共用 512 MiB；未缓存或已过期时照常在线播放。

扫码登录成功或启动时恢复登录后，帐号收藏会自动合并到「我喜欢的音乐」。已有收藏保留，同一首在线歌曲不会重复出现。在本机点爱心不会改动华为帐号收藏。

切歌时，侧栏、播放栏和主区背景随当前封面变色；无法从封面取色时，按曲目配色。

点击播放栏音量左侧的播放模式按钮，可在列表循环与随机播放之间切换。点击「词」打开置顶的双行桌面歌词。歌词窗口可拖动，可切歌、播放或暂停；在设置中可调整字号和高亮颜色。点击歌词面板右上角的锁可锁定歌词。锁定后，鼠标移出面板时只显示歌词，点击歌词可穿透到下方窗口。鼠标移入面板时，右上角会显示闭锁图标，点击即可恢复面板和工具栏。

主窗口的最小化、最大化/还原和关闭按钮位于搜索栏右侧。拖动顶栏空白处可移动窗口，双击可最大化或还原。

## 扫码登录

在 `hw-music.exe` 同目录创建 UTF-8 的 `.env` 文件（从源码构建时是 `build/.env`）。每行填写一个 `名称=值`，保存后重新启动。已设置的同名进程环境变量优先于文件；`.env` 已被 Git 忽略。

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

在线播放时，客户端从播放响应中读取歌词。带时间的歌词会随播放高亮，可以点击跳转；纯文本歌词按行展示。平台未返回歌词时显示「暂无歌词」。两边已经使用和仍缺少的第三方接口见[与听澜的对照表](docs/architecture.md#与听澜的第三方接口对照)。

## 桌面热更新调试

在 Windows 双击仓库根目录的 `dev.cmd`，或在根目录的 PowerShell 运行 `.\dev.cmd`。脚本会启动 Vite 并打开桌面窗口。修改并保存 `frontend/src/` 下的 Vue、TypeScript 或样式文件，窗口会自动更新。关闭这个桌面窗口会同时停止本次启动的 Vite。

首次启动时，脚本会按需安装前端依赖并构建缺少的前端资源。每次启动都会构建 `build/hw-music-dev.exe`，可在窗口中右键选择 `Inspect` 打开开发者工具。发布版 `build/hw-music.exe` 关闭开发者工具，主界面、桌面歌词和授权页均不显示浏览器默认右键菜单。热更新桌面窗口支持扫码登录和在线搜索；登录配置仍从 `build/.env` 读取，修改配置后需重启脚本。直接用浏览器打开 Vite 地址只能调试界面，不能登录。

## 从源码构建

需要 Node.js 22.12+、pnpm（版本见 `frontend/package.json` 的 `packageManager`）、Go（版本见 `backend/go.mod`）和 Windows WebView2 Runtime。在仓库根目录运行：

```powershell
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend run build
$env:GOTOOLCHAIN = 'auto'
go -C backend build -ldflags "-H windowsgui" -o ../build/hw-music.exe ./cmd/hw-music
.\build\hw-music.exe
```

单独调试界面时运行 `pnpm --dir frontend run dev`。桌面版将构建后的界面和演示音频嵌入可执行文件。前端用 `pnpm --dir frontend run lint` 检查代码规则，用 `pnpm --dir frontend run format:check` 检查格式。完整提交前检查见 [AGENTS.md](AGENTS.md)。

## 演示素材

《地出》和《返航以后》的器乐旋律及同步展示文字为本项目创作。两张封面均取自 NASA 阿波罗 8 号任务的 [Earthrise（AS08-14-2383）](https://images.nasa.gov/details/as08-14-2383)；《返航以后》的暖色余晖版本由同一张照片裁切、调色而成。

Windows 应用图标使用「珊瑚金渐变音符图标」，侧栏 HW Music 名称旁使用透明的「渐变彩色音乐符号」。
