# Desktop

> **翻译说明：** 本文是[英文原文](../../../contribute/architecture/desktop.md)的简体中文派生翻译。若中英文存在语义冲突，以英文原文为准。
> **读者：** 贡献者 · **状态：** 当前
>
> 构建与使用说明：[`cmd/buildmax-desktop/README.md`](../../../../cmd/buildmax-desktop/README.md)

## 用途

Desktop 是 CLI 所用同一 Agent 运行时的原生本地界面。Wails 托管 React 前端，将其绑定到 `internal/interface/desktop.App`；本地聊天执行不会调用 Portal 后端。

`Project` 是会话所属的本地工作单位：一个 Git 仓库及其全部 worktree，或一个普通文件夹。Desktop 不维护自己的 Project 记录，而是通过 CLI 使用的同一个 `agentapp.ProjectManager` 解析，因此两个界面打开同一仓库时对应同一个 Project。它不是服务器的 Space、Issue 或 Project 领域模型。

## 模式

Desktop 与 CLI 一样，使用以下两种模式之一：

| 模式 | 含义 |
|---|---|
| `local` | Agent 在本机运行，使用 `settings.yaml` 中的模型，无需服务器。 |
| `server` | 同一个本地 Agent，加上已登录的 BuildMax 账户：提供托管模型，并连接 Space 中的工作。 |

模式不改变 Agent 的运行位置：聊天始终由 `agentapp` 在本地执行。服务器提供身份及其管理的模型，因此 Portal 登录是连接器而非准入门槛。参见[界面定位](../../design/界面定位.md)。

`GetAuthStatus` 返回已登录账户，不提供模式字段：凭据本身就是模式。`<BUILDMAX_HOME>/auth.json` 中存有登录信息时报告 `server`，没有时报告 `local`；不会再保存一个并行状态，因为同一事实的第二份记录就是第二个权威来源。服务器不再认可的登录会报告过期：应用保留托管模式并拒绝运行，不会悄悄使用本地模型；用户可以重新登录或退出。`Logout` 撤销会话并删除凭据，删除凭据本身就完成了向本地模式的切换。参见[客户端模式](../../design/客户端模式.md)第 3 和第 8 节。

登录页（`LoginPage.jsx`）提供 Portal 确认为原生客户端带来的两种登录方式（设计
[企业身份 §14.7](../../design/企业身份与访问.md)）。`GetAuthMethods` 为输入框中的地址读取 `GET /api/auth/methods`，`lib/signInLayout.js` 按 `local_login` 布局：`all` 时密码表单在前、浏览器在下；`system_admins` 时浏览器在前，密码表单收在“管理员使用密码登录”之后；`off` 时只有浏览器。配置了 SSO 提供方时，浏览器按钮写出其名称。服务器应答之前页面不提供任何登录方式，只有地址与**继续**（该输入框的提交，失去焦点时也会执行），因此 SSO 账户绝不会看到一个必定拒绝它的密码表单。读取方法失败时显示服务器不可达，两种方式都不提供。密码表单中，由运维人员签发的登录码用于认领新账户或找回忘记的密码。

`StartBrowserSignIn` 发起请求，通过 Wails 的 `BrowserOpenURL` 运行时调用在完整 URI 打开系统浏览器，并在 Go 中用 `internal/interface/client` 里与 CLI 共用的循环轮询（`sign_in.go`）。轮询密钥不会进入 webview。确认后的登录经由与密码登录相同的 `saveLogin` 路径保存，结果（`signed_in`、`denied`、`expired` 或 `failed`）以一个 `desktop/browser-sign-in` 事件送达。等待面板的**重新打开浏览器**、**复制链接**与**取消**分别调用 `OpenBrowserSignInAgain`、`CopyBrowserSignInLink`（Wails 剪贴板）与 `CancelBrowserSignIn`。取消或离开页面会停止轮询，请求随后在服务器上未兑换而过期。两种登录方式都会把主机名与操作系统作为会话的客户端标签发送。服务器地址的初始值来自 `GetDefaultServerURL`：即 `settings.yaml` 的 `server_url`（或 `BUILDMAX_SERVER_URL`），否则为空；与 `buildmax login` 不同，Desktop 不提供本机服务器的兜底地址。该页面会替换整个外壳，因此自带语言和主题切换。

## 层次

| 路径 | 职责 |
|---|---|
| `cmd/buildmax-desktop/main.go` | 精简的进程入口、日志、嵌入资源检查 |
| `internal/interface/desktop` | Wails 生命周期、Go 绑定、Project/Session 状态、流式传输、审批和终端 PTY |
| `desktop/frontend` | React UI 和生成的 Wails 绑定 |
| `desktop/assets_embed.go` | 在 `desktop` 构建标签下嵌入生产前端 |
| `cmd/buildmax-desktop/wails.json` | Wails 构建配置 |

`App` 按 Project 文件夹惰性创建一个 `agentapp.AgentApp`，并为定时与无 Project 的运行按工作目录各创建一个；它们一直缓存，直到插件操作、登录或退出登录时全部丢弃（`rebuildRuntimes`），使下一个请求按当前插件清单与模式重新组装。本地定时任务把模型与保存时的目的地（`local` 或部署 URL）一起存储；`checkScheduleModel` 会拒绝在另一模式下或在该模式已不提供的模型上触发，缺少其中任一项的任务会保持暂停，直到再次保存。运行按 Session 调度：调度键是 `runKey`，即 Project 加 Session ID，因此每个 Session 最多一个进行中的运行，而同一 Project 的不同 Session 可以并发运行。关闭时回收全部终端 shell、取消活动运行并关闭全部缓存运行时。

## 数据与运行时流程

1. 前端调用生成的 Wails 绑定，例如 `SendMessageStream`。
2. `App` 解析本地 Project，并在需要时创建共享的 `AgentApp`。
3. 核心运行发出 LLM、工具、用量和流事件。
4. 桥接层通过 Wails 转发这些事件（事件名为 `desktop/*`）。
5. React 前端渲染增量内容，并通过 `RespondApproval` 返回审批决定，同时带上所回答请求的 `approval_id`；`AskUser` 问题的答案通过 `RespondQuestion` 返回，并带上 `question_id`。
6. 会话持久化和持久 trace 由 `agentapp` 处理，与 CLI 完全一致。

每个 Session 最多一个运行正在进行。Session 的运行进行期间向它提交的提示词会排队：`SendMessageStream` 返回从 1 开始的队列位置（0 表示启动了运行），`QueuedMessages` 重新读取 Session 的队列。全新聊天以空 Session ID 为键，因此同一 Project 中的新聊天在获得 ID 之前仍会串行。队列通过 `RunPromptOpts.Pending` 交给运行，因此排队提示词通常会在下一次迭代边界加入当前回合；之后入队的内容由运行 goroutine 的回合循环继续接收。两种情况下前端都会收到 `desktop/message-dequeued`；hook 拒绝消息时收到 `desktop/message-blocked`，但拒绝不会终止运行本身。`CancelRun` 在取消前丢弃队列。参见[排队消息](../../design/排队消息.md)。

完成的回合还会发出 `desktop/turn-digest`：简短回顾本回合做了什么，以及回合以提问结束时用户可能即将输入的答案。它按回合而非按运行发出，因为排空队列的一个运行会执行多个回合，每份回顾仅描述自己的回合。因此事件在回合结束、仍持有会话时发出，而不是与 `desktop/stream-done` 一起发出。两部分都不属于对话内容，所以前端将其放在 `messages` 旁而非其中；`desktop/stream-done` 会从会话重新加载消息列表，而 digest 不在会话中。回顾渲染为线程末尾的 `notice` 行；建议成为 `ChatComposer` 的幽灵文本，在输入为空时作为占位符显示，按 Tab 接受。`settings.yaml` 中的 `agent.turn_digest` 可以分别关闭两部分。终端中的相同功能见 [tui.md](tui.md)。

## 命令面板

聊天输入提供与 TUI 相同的斜杠命令，通过键入触发：开头的 `/` 打开面板（`ChatInput.jsx`），列出命令与 Project 的 skill，并按斜杠后的内容筛选。选择命令会打开对应面板或执行动作；选择 skill 会将其 `/name` 放入编辑框待发送。状态栏不再有一排按钮：保留模型选择器、Git 分支和运行状态，其他功能都是命令。

命令集来自共享的 `internal/interface/slashcmd` 注册表，经 `GetSlashCommands` 绑定读取，让 TUI 和 Desktop 从同一来源提供相同命令与说明。每个命令映射到已有绑定或轻量的新绑定：`/info` 对应 `GetSlashInfo`（会话统计；记忆部分复用 `ProjectMemory`），`/tools` 对应 `GetSlashTools`，`/worktree` 对应 `GetSlashWorktrees`，`/compact` 对应 `CompactProjectSession`，后者像运行一样取得会话写锁，有运行进行时会被拒绝。Desktop 唯一不提供的命令是 `/sessions`，因为侧边栏始终显示会话列表；注册表按界面记录这一差异。

## 会话所有权

Desktop 不在调用间持有会话。运行打开会话，在包括排队提示词在内的整个生命周期中持有它，并在发出 `desktop/stream-done` 之前释放，因此响应此事件的前端会发现会话可用。其他操作要么不取写锁地读取（`GetSession`、`GetRunStatus`、`GetHistoryPoints`），要么临时打开再关闭（`RewindSession`、`ForkSession`）。

这使“运行进行中不可操作”自然得到强制执行，无需额外标志：历史移动获取写锁，运行正持有该锁就是它发现无法继续的方式。绑定将其转换成指明会话忙碌的消息。这些操作都不触发会话生命周期 hook：用户编辑历史时没有任何会话开始或结束，临时打开只是 Desktop 所有权模型的实现细节，不应成为 hook 可见的事件。

Project 元数据位于 `<BUILDMAX_HOME>/projects/<project_id>/`，旁边的 `memory/` 中每条记忆一个文件，与 CLI 共享，详见[本地 Project 记忆](../../design/本地项目记忆.md) §8。Session 仍位于顶层 `<BUILDMAX_HOME>/sessions/`，按 ID 指定所属 Project；设置、trace、认证和日志使用 `BUILDMAX_HOME` 下的常规路径，Project 源文件保留在用户选择的文件夹。

`/info` 面板的 **memory** 标签页列出 Project 记住的内容，并展示单条记忆正文，读取与 CLI 和 TUI 相同的存储。它有意保持只读：记忆是用户可以直接编辑的 Markdown 文件，标签页会显示目录，`buildmax project forget` 负责删除和清空，`--no-project-memory` 负责单次运行禁用。已完成的[本地 Project 记忆](../../design/本地项目记忆.md) §11.5 将它们保留为权威控制路径，不再添加 Desktop 专用写入界面。

Desktop 在默认工作区打开 Project，因此这里一个 Project 对应一个根目录，运行时缓存只按 Project 索引。添加文件夹是解析而非创建：已列出仓库的 worktree 会打开该仓库的 Project。删除 Project 与删除其会话是独立决定；`DeleteProject` 会拒绝仍拥有会话的 Project，除非调用者明确要求一起删除。

## 工作区 Tab、窗格与终端

Project 的中央界面是由 tab 组成的网格。每个 tab 渲染一种类型的活动——`chat`、`terminal`、`file`、`diff` 或 `browser`——并以 `(kind, ref)` 对标识（`desktop/frontend/src/lib/tabs.js`），因此打开一个已经打开的活动会聚焦现有 tab，而不会重复创建。聊天的 ref 是其 Session ID，终端的是其 PTY ID，文件或 diff tab 的是相对工作区的路径，浏览器 tab 的是它所展示页面对应的 Session。一个 Project 最多有一个尚未获得 ID 的新聊天；tab 栏的 `+` 用于开启它。聊天和终端 tab 可以重命名：聊天会重命名其 Session，终端只重命名 tab。

侧边栏（`desktop/frontend/src/components/Sidebar.jsx`）分三层，每层只有一种样式：全局入口（Home、Schedules，以及服务器模式下的 Issues）、分区（Projects，以及当前打开的 Project 自己的分区）和行。选中态只标记主区正在显示的内容，因此切到其他入口会清除会话高亮。Project 分区只在主区是 Project 工作区时存在；分区标题是 Project 名称，它与 Projects 列表之间的高度可以拖动调整，并按机器记住。它索引 Project 的工作区，只负责浏览，用图标按钮在两种模式间切换：**Files** 逐层列出目录树（`ListWorkspaceDir`，隐藏 `.git`）；**Changes** 类似源代码管理视图，分为两组。第一组列出未提交的工作区 diff（`GetWorkspaceDiff`）。第二组是工作区 `HEAD` 的只读提交历史，按时间倒序、每次加载 50 条（`ListCommits`）；展开一个提交会列出它相对第一父提交改动的文件（`GetCommit`），因此合并提交显示的是其分支带入的改动。单击打开预览文件或 diff tab，下一次浏览单击会替换它；双击打开固定的 tab。提交中的文件以携带该提交的 diff tab 打开，只读取这一个补丁（`GetCommitFileDiff`）。这些绑定都像文件树一样按会话解析工作区，因此在独立 worktree 中运行的会话显示的是该 worktree 的分支和历史。

`desktop/frontend/src/lib/panes.js` 将 tab 排布为若干行窗格，每个窗格是一个 `tabs.js` 状态。新打开的 tab 进入获得焦点的窗格。向右拆分在焦点窗格所在行中添加窗格，向下拆分添加一行；两者都创建一个空窗格，焦点离开时若仍为空就被移除。拖动 tab 可以把它移到另一个窗格，或在同一 tab 栏中重新排序，被移空的窗格会被移除。平铺把每个 tab 放入各自的窗格，排成最多三列的近似方形网格；收起则把它们重新收拢到一个窗格。窗格之间有可见分隔线，但不能拖动调整大小；侧边栏宽度以及其中 Project 分区的高度，是工作台中仅有的可拖动调整的分割。

终端在切换 tab、移动窗格、平铺和切换 Project 时保留其模拟器。`TerminalHost` 把每个 xterm portal 到各自永不改变的宿主元素中；`App` 在窗格槽位与隐藏停放区之间移动该元素，因为改变 portal 的容器会重新挂载模拟器并丢失回滚内容。停放或隐藏的终端尺寸为 0×0，因此 `TerminalPane` 会跳过建议尺寸退化的 fit（把缓冲区重排成细条会逐出回滚内容并调整 PTY 大小），并在其 tab 变为活动时重新 fit。切换 Project 时，离开的 Project 布局连同其 shell 被暂存并停放，而不是被终止。

每个 Project 的布局保存在 webview 的 `localStorage` 中，键为 `bm.desktop.workspace.<project_id>`。终端 tab 保存标题和稳定的恢复键，但不保存 PTY ID，因为 shell 随进程结束。下次启动时，每个已保存的终端在 Project 工作区中以全新 shell 重新打开，其快照作为静态文本写在新提示符上方；无法打开的 shell 会连同因此变空的窗格被丢弃，恢复键已不在布局中的快照会被清理。

`terminal.go` 负责 PTY。`TerminalOpen` 在 Project 的默认工作区启动用户的 `$SHELL -i`（回退为 `/bin/bash`），使用用户未经清洗的环境：终端 tab 是用户自己的权限，不是 Agent 的 Bash 工具，除 Wails 桥接外没有任何路由或 socket（参见[界面定位](../../design/界面定位.md) §5.4）。输出以每块最多 32 KiB 的 base64 分块经 `desktop/terminal/data` 发出，退出码经 `desktop/terminal/exit` 发出，两者都以 strand ID 为键；`TerminalWrite`、`TerminalResize`（忽略非正尺寸）和 `TerminalClose` 作用于单个 strand。输出泵是进程 `Wait` 的唯一调用者，因此关闭 tab 会终止 shell 并等待输出泵回收它。退出事件的 `requested` 标志区分 Desktop 主动发起的关闭（关闭 tab、删除 Project、退出应用）与 shell 自行结束；只有后者（例如用户输入 `exit`）会关闭该终端的 tab，因此退出应用时终端仍保留在已保存的布局中。前端在输出稳定 1.5 秒后序列化最多 1,000 行回滚内容并调用 `SaveTerminalSnapshot`；`internal/infra/localterminalsnapshotstore` 把全部快照保存在 `<BUILDMAX_HOME>/terminal-snapshots.json` 中，以 Project 和恢复键为键，单个快照上限 256 KiB，超出时保留末尾。

文件 tab 通过 `ReadWorkspaceFile` 读取，预览上限 512 KiB，遇到二进制内容（NUL 字节）时只报告而不返回。路径会被规范化，使 `..` 无法越过根目录；根目录是 Session 自己的工作区（worktree，如有），否则是 Project 的默认工作区。`WriteWorkspaceFile` 写入同一根目录并返回新的预览；`FileView` 只对既非二进制也未截断的预览提供编辑，因此保存永远不会改写只持有部分内容的文件。

每个聊天 tab 是绑定到一个 Session 的 `ChatSession`：它持有该 Session 的对话记录和运行状态，只处理带有其 `session_id` 的事件。新聊天在运行开始前没有 ID；运行在任何流事件之前发出一次带有所创建 ID 的 `desktop/session-adopted`，且只有以新聊天开始的运行会发出，因此即使其他 Session 正在流式输出，待定 tab 也能获得正确的 ID。获得 ID 时不会重新加载 Session：此时运行尚未写入提示词，所以 tab 保留发送时建立的对话记录，在本轮结束时再读回 Session。既无文本也无工具调用的助手消息不渲染任何内容。

工具审批按运行划分。每个 Project 运行都有自己的审批处理器，`App` 以新生成的 `approval_id` 持有每个未回答的请求。`desktop/approval-request` 携带该 ID、Project 以及该运行的 Session ID；此时新聊天已经获得了自己的 ID，因此两个新聊天不会共用同一个提示。前端为每个 Session 保留一个待处理请求，只在该 Session 的聊天 tab 中显示（隐藏的 tab 再次显示时请求仍在），并通过 `RespondApproval(approval_id, decision)` 回答。一个 ID 只能回答一次：未知、已回答或已撤回的 ID 会返回错误且不会到达任何运行。取消一个运行只会撤回它自己的请求，运行结束时前端也会丢弃该 Session 的请求。审批快捷键只在获得焦点的 pane 中生效，因此一次按键不会同时回答两个 Session。“本 Session 内允许”的授权由 `agentapp` 按 Session 保存，不会延续到该 Project 的其他 Session。

`Edit` 或 `Write` 的请求还携带 `file`：提示发出时目标文件的状态，在该 Session 的工作区根目录下读取。读取使用 `util.ResolveRealPath`，它会跟随符号链接，并拒绝物理位置在该根目录之外的路径；对于二进制文件或超过 512 KB 预览上限的文件，它不返回内容，而是由 `file.unavailable` 说明原因。`ApprovalPanel` 在该内容上重放工具的替换（`lib/toolChange.js`），并用 `LineDiff` 渲染结果，行级 diff 在前端计算（`lib/linediff.js`）。每个提示都以选中“Allow once”开始；只有方向键会移动选择。快捷键在 window 上监听，但只有按键事件的目标是该面板或 document body 时才生效，因此在输入框或其他字段中键入的按键永远不会回答提示，提示也不会抢走焦点。

`AskUser` 问题沿用同样的按运行、按 ID 模型。每个 Project 运行还会得到一个 `runQuestioner`，`App` 用同一套 `pendingAnswers` 记账保存未回答的问题。`desktop/question-request` 携带 `question_id`、Project 与 Session ID 以及 `questions`。前端在该 Session 的输入框上方逐个显示这组问题，并通过 `RespondQuestion(question_id, answers, declined)` 作答，每个问题一个答案。非忽略的空答案会被拒绝。只有 Project app 会设置 `EnableAskUser`；为定时运行和无项目会话按目录托管的 app 从不提供该工具。见[设计记录](../../design/Agent向用户提问.md)。

两个待处理映射还会输入 `waitingOn`（`lib/approvals.js`），它给出正在等待用户的 Session 与 Project。`TabBar` 会标记处于等待状态但未激活的聊天 tab，侧边栏会标记对应的会话行、项目行以及折叠起来的 Projects 标题，这样在屏幕外弹出的提示也能被发现。

浏览器 tab 显示某个 Session 中 Agent 浏览器页面的只读实时视图，由 `desktop/browser/frame` 屏幕流渲染。

状态栏是全局的：在 Home 和 Project 中都包含侧边栏开关（同一个按钮负责隐藏和显示侧边栏）、Launchpad 和主题切换，打开 Project 时还会增加新建终端和网格/tab 切换控件。Launchpad 是一组快速启动条目（应用、可执行文件、文档或 URL，可带参数），由 `internal/infra/locallaunchpadstore` 保存在 `<BUILDMAX_HOME>/launchpad.json` 中。条目是全局的，而不是按 Project 划分。`LaunchEntry` 把目标交给操作系统（macOS 上用 `open`，Windows 上用 `start`，Linux 上用 `xdg-open` 或直接执行目标），且不等待其结束，因此固定的网站在默认浏览器中打开，而不是在 tab 中。Launchpad 按钮打开一个列出条目和添加操作的菜单；按网址添加网站和移除条目需要表单，因此各自打开一个对话框。网站对话框接受主机名带点、`localhost` 或 IP 字面量的 http(s) 地址，未写协议时补上 `https://`，其他输入在交给操作系统之前就被拒绝。

界面文案来自 `desktop/frontend/src/i18n/`：每个区域一个文件，英文与简体中文放在一起，
使用与 Portal 相同的 `@buildmax/gui` `LocaleProvider` 与翻译函数。`main.jsx` 用该
provider 包裹整个应用，因此 `App` 自身也能翻译其横幅与状态栏。语言在用户菜单中选择，
与主题一样保存在 webview 的本地存储中。`catalog.test.js` 会在某个键缺少中文或占位符
不一致时失败。未包裹 provider 渲染的组件（例如组件测试中）显示英文。

对话框、抽屉、菜单、操作按钮和图标都来自 `@buildmax/gui`。每个对话框都是 gui 的 `BaseModal`：
`components/Modals.jsx` 包含新建 Project、`InfoModal`（大尺寸、可滚动的形式，供斜杠命令的列表、
History 选择器和定时任务对话框使用，操作栏固定在底部）以及用于破坏性确认的 `ConfirmModal`。后台作业抽屉是从末端边缘
滑入的 gui `Drawer`。它们打开时把焦点移入，Tab 不会离开，Escape 关闭，并把焦点还给打开它的元素；
在对话框之上打开的确认框会独自响应 Escape。`Overlays.test.jsx` 逐类检查这些行为。所有菜单都来自 gui：用户菜单、项目与对话行菜单以及
Launchpad 以及输入框的模型选择器（`/model` 也会打开它）使用 `Menu`，tab 条的右键菜单使用 `ContextMenu`，它在指针处打开，也可用上下文菜单键打开。
输入框的上下文用量在 gui 的 `Popover` 中显示具体数字：这是一个非模态面板，打开时获得焦点，按 Escape、Tab 或点击外部时关闭。
斜杠命令列表是输入框自己的组合框候选项：焦点留在文本框中，由文本框的方向键和 Enter 驱动。
从对话行菜单删除对话前会先确认，与清空项目对话、删除项目一致。它们都可用方向键移动，Escape 或 Tab 关闭，并把焦点还给打开它的元素。页面、对话框和
横幅中的操作使用 gui 的 `Button` 与 `IconButton`。原生 `<button>` 只保留在专门控件中：tab 条与分段
切换、树和列表行、状态栏以及面板和 tab 的边框控件、输入框、审批选项，以及文件视图的工具栏。图标来自 gui 的图标集；
tab 条为每种 tab 显示一个线条图标。最大化的窗格在遮罩之上浮于网格前方，但它是工作台的一种布局，
不是对话框。

## Space Issues

服务器模式下，侧边栏会多出 **Issues** 入口（`components/IssuesView.jsx`）；本地模式和登录过期时它不存在，
离开服务器模式会让主区回到工作台。这个视图是本地 Issue 工作中属于人的那一半（见
[界面定位](../../design/界面定位.md#55-本地-issue-工作)）：它跨 Space 列出本人负责的未完成
Issue，显示单个 Issue 的描述、子 Issue 和最近讨论，可以改变状态并发表评论。

绑定位于 `internal/interface/desktop/issues.go`，使用已保存的登录，调用 CLI 的 `buildmax issue` 命令所用的
同一组 `internal/interface/client` 路由。`ListMyIssues` 把读取失败的 Space 作为警告返回，而不是丢弃。
`SetIssueStatus` 只发送给定的版本号和状态，并把 409 报告为 `conflict`，视图据此重新加载。
`CommentOnIssue` 发送时不带 `author_kind`，因此评论属于本人，而不是一条 `local_agent` 汇报。`GetIssueDetail` 会读取每条 Agent 评论背后的运行（`GET /api/spaces/{id}/task-runs/{run}`），当该运行失败时把评论标记为 `run_failed`，并附上指向该运行 Task 的 Portal 路由；视图于是先引向 Portal，而不是展示服务器的错误。读取不到的运行会让评论保持原样。

服务器模式下，Home 以“等待你处理”开头（`components/NeedsMeSection.jsx`）。`internal/interface/desktop/needs_me.go` 中的 `ListNeedsMe` 只读取一次 `GET /api/needs-me`（服务器已跨此人的各 Space 合并好），仅为视图整理其形状；读取失败是错误，而不是部分答案。Issue 在 Issues 视图中以选中状态打开。运行与 Workflow 请求带有 Portal 的 hash 路由；`OpenInPortal` 只接受这种路由，并在系统浏览器中于已登录的服务器上打开它。

**Start chat** 是一次交接，而不是关联。`src/lib/useChatStart.js` 负责在 Project 中新开聊天，供侧边栏的
“+”、新打开的 Project 和 Issue 使用：它按 Project 保存一份一次性草稿；当该 Project 不是当前 Project 时，
它记下这次新开，等 App 的 Project 切换 effect 恢复该 Project 的布局时，聚焦一个新聊天，而不是上次位于
前台的 tab。`ChatInput` 用草稿填充输入框一次。它不随 tab 布局保存，也没有会话记录这个 Issue；只有本人
发送后，草稿才成为对话的第一条消息。

## 构建边界

`desktop/frontend` 是嵌套 Go 模块，避免根 Go 命令遍历 npm 包。Vite 输出到该嵌套模块之外的 `desktop/dist`，使 `desktop/assets_embed.go` 能将其嵌入。

`desktop/frontend` 必须在 Vite 配置中对 react、react-dom 和 react/jsx-runtime 去重。`@buildmax/gui` 是通过符号链接连接的 `file:` 依赖，将 react 外部化，并把 react 作为 peer 安装。不去重会导致包中出现两个 React 实例，负责渲染的实例的 hook dispatcher 为 null，窗口打开后空白。`internal/architecture` 有测试检查这一点。

嵌入文件受 `desktop` 构建标签保护。不带标签时，stub 让新克隆仓库上的 `go build ./...`、`go vet ./...` 和 `go test ./...` 仍然有效。可运行的原生应用必须带此标签构建；`./make build` 会构建前端并调用 `go.mod` 固定的 Wails 版本。

## 修改检查清单

- 将 Wails 绑定保留在 `internal/interface/desktop`；不要在前端或命令包中组装另一套 Agent 运行时。
- 共享展示保留在 `gui`，Desktop 专属状态保留在 `desktop/frontend`。对话框、抽屉、菜单、操作按钮和图标取自 `gui`；Desktop CSS 可以安排它们的位置和尺寸，但不重新定义其样式。
- 颜色取自 `gui/src/theme.css` 的 token；Desktop CSS 不包含颜色字面量，也不引用未定义的自定义属性，由 `./make check desktop` 强制执行。`desktop/frontend/src/lib/terminalTheme.js` 中的 xterm 配色是唯一例外。
- 修改持久化 Desktop 状态时保留 JSON 字段名和 Project 文件格式。
- Go 桥接变更用 `./make test` 测试；前端变更用 `./make check desktop`；原生打包边界用 `./make build`。

## 相关文档

- [概览](overview.md)
- [Agent 循环](agent-loop.md)
- [Session](session.md)
- [CLI](cli.md)
- [共享 GUI 与前端](../repo-layout.md#frontends)
