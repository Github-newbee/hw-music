# HW Music 开发约定

本文件适用于仓库根目录及全部子目录。HW Music 是 Go + MyGo/WebView2 + Vue 3 的 Windows 桌面音乐客户端，以 Windows x64 为主要验收平台。下文命令从**仓库根目录**运行。Go 版本以 `backend/go.mod` 为准，pnpm 版本以 `frontend/package.json` 的 `packageManager` 为准。

## 范围与代码定位

- 先明确要改变和必须保留的行为，读入口、直接调用方和相关测试，再确定验收方式。保留用户已有改动；不顺带重排代码、升级依赖或改变文案。
- 有 `.codegraph/` 索引时优先用 `codegraph_explore` 查调用关系；没有就读文件、检索源码，不自行建索引。目录和协议说明见 [桌面端架构](docs/architecture.md)，启动、授权配置和构建步骤见 [README](README.md)。

## 前后端边界与编写规范

| 位置 | 负责 | 不负责 |
| --- | --- | --- |
| `frontend/src/App.vue`、`components/`、`composables/` | 展示与交互、音频元素、播放队列、搜索分页、收藏和授权状态轮询 | 保存令牌、直接请求华为接口 |
| `frontend/src/api/desktop.ts` | `/api/` 路径、方法、类型、桌面请求头和错误解码 | 操作 DOM 或决定界面状态 |
| `backend/cmd/hw-music/`、`internal/webassets/`（位于 `backend/` 下） | 组装入口、嵌入 Vite 产物 | 业务逻辑、手工维护 `dist/` |
| `backend/internal/desktop/` | 窗口生命周期、可信窗口校验、路由、登录配置与进程内会话 | 华为平台请求细节 |
| `backend/internal/huawei/` | OAuth/PKCE、音乐会话验证、搜索、播放响应与资源 URL 校验 | 引用桌面窗口或持久化用户会话 |

- **前端：**使用 Vue 3、严格 TypeScript 和 Tailwind CSS 4。样式写成可静态提取的工具类；`src/styles/style.css` 仅用于 Tailwind 导入、主题和共享变体。不写原生选择器、组件 `<style>`、内联样式或动态拼接类名。保留键盘焦点、可访问名称及紧凑窗口布局。
- 搜索响应不能覆盖更新的查询，播放解析不能替换后来选中的歌曲；离开页面或卸载时清理相应计时器。改收藏结构时考虑已存在的 localStorage 键和值。接口变动同时更新 Go 路由、`api/desktop.ts` 类型、调用方及文档，不另起本地 HTTP 服务。
- **后端：**默认用包内符号，跨包只导出调用方需要的操作。耗时网络请求不阻塞窗口线程；按 MyGo 约定回到 UI 线程执行窗口操作。共享会话状态持锁访问，不持锁等待网络；已退出或被替换的登录尝试不得回写会话。
- 主窗口 API 保留调用窗口和请求头校验。授权页使用隔离会话，保留导航、回调、state 和资源域名校验。令牌只在 Go 进程内使用；仅已验证的音乐会话可保存到当前用户的 Windows 凭据管理器，退出时清除。令牌不进日志、前端或普通文件；`.env` 位于 exe 同目录，不进仓库。
- Go 错误在可处理处处理；需要保留错误身份时用 `%w`。测试放在所属包的 `*_test.go`，使用标准库 `testing`，通过可控 HTTP 响应覆盖成功、拒绝及边界场景，不依赖真实账号、网络或窗口。

## 依赖、格式与资源

- 前端仅使用 pnpm，在 `frontend/` 维护 `package.json` 和 `pnpm-lock.yaml`。改依赖用 `pnpm --dir frontend add <包>`（开发依赖加 `-D`），两文件一起提交；不手改锁文件、不生成其他包管理器的锁。Go 依赖变动同步维护 `backend/go.mod`、`backend/go.sum`。
- 文本用 UTF-8。前端用 Oxc 的 **Oxfmt**，写入用 `pnpm --dir frontend run format`，只读检查用 `format:check`；不要另加 Prettier 或用 linter 代替格式检查。Go 源码用 `gofmt -w <改动的.go文件>`。不要格式化依赖、锁文件和生成物。
- 前端代码规则由 **Oxlint** 的 `frontend/.oxlintrc.json` 管理。`pnpm --dir frontend run lint` 检查 `src/` 中的 TypeScript、Vue 单文件组件的脚本及 Vite 配置；启用正确性规则，禁止显式 `any` 和遗留 `debugger`。错误或警告都会使检查失败。Oxlint 不替代 Oxfmt，也不替代 `vue-tsc` 的类型检查。
- 演示封面和音频放 `frontend/public/`，保留来源声明。`backend/internal/webassets/dist/` 只能由前端构建生成，不用占位页面绕开 `go:embed`。

## 验证与提交前门槛

开发时先跑与改动及直接调用方相关的检查。**提交前（含仅文档的提交）**，从根目录按顺序运行以下 PowerShell 命令；每一步成功后才继续。先构建前端，因为 Go 编译与包测试需要真实嵌入资源。

```powershell
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend run format:check
pnpm --dir frontend run lint
pnpm --dir frontend run build

gofmt -l backend/cmd backend/internal
go -C backend test ./...
go -C backend vet ./...

git status --short
git diff --cached --check
git diff --cached
```

- `gofmt -l` 必须无输出；前端 `build` 包含 `vue-tsc --noEmit` 和 Vite 打包。检查失败、未执行或检查后又改了内容，都不能记作通过。只读检查不自动修改文件；修复后重跑受影响的步骤。
- 依赖、构建或嵌入资源变更：运行 `go -C backend build -ldflags "-H windowsgui" -o ../build/hw-music.exe ./cmd/hw-music`，在 Windows 启动新 exe，确认主界面和演示资源可加载。界面变更验默认和紧凑窗口；涉及音频时验播放、切歌及进度拖动。
- 登录、搜索或在线播放变更：先做离线回归，再在桌面宿主验受影响的真实流程（如扫码、退出、游客搜索分页、试听）。没有账号或服务不可用时注明未验证项，不用 mock 或 Vite 预览代替端到端结论。
- 检查实际待提交的补丁，只包含本次任务。使用选择性提交工具时审阅其草稿，不暂存他人修改。排除 `node_modules/`、`dist/`、`build/`、`.env`、WebView2 用户数据、日志和本机缓存。不得用 `--no-verify`、扩大忽略范围或删除有效断言来取得通过。

## Git 提交与发布

使用 Conventional Commits：`<type>(<scope>): <简短说明>`，范围可省略。类型用 `feat`、`fix`、`docs`、`refactor`、`style`（仅格式）、`test`、`build`、`ci`、`chore`；范围可用 `frontend`、`desktop`、`huawei`、`assets`。例如 `fix(frontend): 防止旧搜索结果覆盖新查询`、`build(frontend): 切换到 pnpm`。

一次提交只表达一个可独立说明的变更。不兼容的协议或配置变更用 `!` 标记，并在正文说明影响和迁移方式。未明确要求时不创建提交、不推送、不打发布标签。
